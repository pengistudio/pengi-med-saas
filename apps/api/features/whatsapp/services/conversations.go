package whatsapp_services

import (
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	clinical_models "pengi-med-saas/features/clinical/models"
	whatsapp_models "pengi-med-saas/features/whatsapp/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The functions here take a handle already bound to the conversation's tenant
// (tenantdb.For / tenantdb.ForTenant); tenantID is only stamped on new rows.

// EnsureConversation finds or creates the tenant's conversation with phone
// (digits-only E.164). A new conversation is linked to patientHint when given
// (the reminder's patient), else to the only patient of the tenant whose phone
// normalizes to phone; with none or several it stays unlinked. An existing
// unlinked conversation is linked to patientHint.
func EnsureConversation(db *gorm.DB, tenantID uint, phone string, patientHint *uint) (whatsapp_models.WhatsAppConversation, error) {
	return ensureConversation(db, tenantID, phone, patientHint, func(phone string) (*uint, error) {
		return MatchPatientByPhone(db, phone)
	})
}

// EnsureConversationIn is EnsureConversation without a hint for a caller that
// handles many chats: it looks new ones up in patients instead of reading the
// clinic's patients again for each.
func EnsureConversationIn(db *gorm.DB, tenantID uint, phone string, patients *PatientPhones) (whatsapp_models.WhatsAppConversation, error) {
	return ensureConversation(db, tenantID, phone, nil, patients.Match)
}

func ensureConversation(db *gorm.DB, tenantID uint, phone string, patientHint *uint, match func(phone string) (*uint, error)) (whatsapp_models.WhatsAppConversation, error) {
	var conv whatsapp_models.WhatsAppConversation
	if phone == "" {
		return conv, errors.New("whatsapp conversation without phone")
	}
	if err := db.Where("phone = ?", phone).Limit(1).Find(&conv).Error; err != nil {
		return conv, err
	}
	if conv.ID != 0 {
		if conv.PatientID == nil && patientHint != nil {
			if err := db.Model(&conv).Update("patient_id", *patientHint).Error; err != nil {
				return conv, err
			}
			conv.PatientID = patientHint
		}
		return conv, nil
	}

	patientID := patientHint
	if patientID == nil {
		id, err := match(phone)
		if err != nil {
			return conv, err
		}
		patientID = id
	}
	conv = whatsapp_models.WhatsAppConversation{TenantID: tenantID, Phone: phone, PatientID: patientID}
	// A concurrent webhook may have created it first: keep that one.
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&conv).Error; err != nil {
		return conv, err
	}
	if conv.ID == 0 {
		if err := db.Where("phone = ?", phone).Limit(1).Find(&conv).Error; err != nil {
			return conv, err
		}
	}
	return conv, nil
}

// MatchPatientByPhone returns the id of the only patient of the tenant whose
// phone normalizes to phone, or nil when there are none or several. Phones are
// free text, so the match is done in Go.
func MatchPatientByPhone(db *gorm.DB, phone string) (*uint, error) {
	var patients []clinical_models.Patient
	if err := db.Select("id", "phone").Where("phone <> ''").Find(&patients).Error; err != nil {
		return nil, err
	}
	var match *uint
	for _, p := range patients {
		if n, err := NormalizePhone(p.Phone); err == nil && n == phone {
			if match != nil {
				return nil, nil
			}
			id := p.ID
			match = &id
		}
	}
	return match, nil
}

// ErrMessageExists: RecordOutbound was given a new message whose WamID the
// tenant already stored (a retried echo, or a message we sent ourselves);
// nothing changed.
var ErrMessageExists = errors.New("whatsapp message already stored")

// createOnce inserts msg unless the tenant already stored its WamID: the
// partial unique index on (tenant_id, wam_id) (code migration DB20261114_1)
// turns a concurrent duplicate into a no-op instead of a second row. It
// reports whether msg was inserted.
func createOnce(tx *gorm.DB, msg *whatsapp_models.WhatsAppMessage) (bool, error) {
	if msg.WamID == "" {
		return true, tx.Create(msg).Error
	}
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(msg)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0 && msg.ID != 0, nil
}

// wamIDStored reports whether the tenant (db is bound to it) already stored a
// message with wamID: a cheap early exit before the insert, which is the real
// guard (createOnce).
func wamIDStored(db *gorm.DB, wamID string) (bool, error) {
	var count int64
	err := db.Model(&whatsapp_models.WhatsAppMessage{}).Where("wam_id = ?", wamID).Count(&count).Error
	return count > 0, err
}

// RecordOutbound puts msg in conv's thread: it creates msg (ID 0) or attaches
// an existing one, and moves the conversation's last message, in one
// transaction. A reply (sent by a user) also clears the unread count: whoever
// answered has read the thread. A new msg whose WamID is already stored is
// not inserted: it returns ErrMessageExists.
func RecordOutbound(db *gorm.DB, conv *whatsapp_models.WhatsAppConversation, msg *whatsapp_models.WhatsAppMessage, at time.Time) error {
	msg.ConversationID = &conv.ID
	msg.Direction = whatsapp_models.DirectionOutbound
	if msg.ContentType == "" {
		msg.ContentType = whatsapp_models.ContentText
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if msg.ID == 0 {
			inserted, err := createOnce(tx, msg)
			if err != nil {
				return err
			}
			if !inserted {
				return ErrMessageExists
			}
		} else if err := tx.Model(msg).Updates(map[string]any{
			"conversation_id": conv.ID, "direction": msg.Direction, "body": msg.Body, "content_type": msg.ContentType,
		}).Error; err != nil {
			return err
		}
		updates := lastMessageUpdates(conv, msg, at)
		if msg.Kind == whatsapp_models.KindReply || msg.Kind == whatsapp_models.KindApp {
			updates["unread_count"] = 0
		}
		// A person answered (from the inbox or the phone app): the assistant's
		// handoff is done.
		if (msg.SentByUserID != nil || msg.Kind == whatsapp_models.KindApp) && conv.NeedsHumanAt != nil {
			updates["needs_human_at"] = nil
			updates["needs_human_reason"] = ""
		}
		return applyConversationUpdates(tx, conv, updates)
	})
}

// RecordInbound stores the patient's message msg in conv's thread, moves the
// conversation's last message and reply window and counts it as unread, in
// one transaction. Meta retries webhooks (sometimes concurrently), so a
// message whose WamID is already stored is skipped: recorded is false and
// nothing changes.
func RecordInbound(db *gorm.DB, conv *whatsapp_models.WhatsAppConversation, msg *whatsapp_models.WhatsAppMessage, at time.Time) (recorded bool, err error) {
	if msg.WamID != "" {
		stored, err := wamIDStored(db, msg.WamID)
		if err != nil || stored {
			return false, err
		}
	}
	msg.ConversationID = &conv.ID
	msg.Direction = whatsapp_models.DirectionInbound
	msg.Kind = whatsapp_models.KindInbound
	msg.Status = whatsapp_models.MessageStatusReceived
	msg.ToPhone = conv.Phone
	if msg.PatientID == nil {
		msg.PatientID = conv.PatientID
	}
	if msg.ContentType == "" {
		msg.ContentType = whatsapp_models.ContentText
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		inserted, err := createOnce(tx, msg)
		if err != nil {
			return err
		}
		if !inserted {
			return ErrMessageExists // a concurrent delivery stored it first
		}
		updates := lastMessageUpdates(conv, msg, at)
		updates["unread_count"] = gorm.Expr("unread_count + 1")
		if conv.LastInboundAt == nil || at.After(*conv.LastInboundAt) {
			updates["last_inbound_at"] = at
		}
		return applyConversationUpdates(tx, conv, updates)
	})
	if errors.Is(err, ErrMessageExists) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// HistoryMessage is one message of the history the WhatsApp Business app
// shared (Coexistence). Msg carries the content (WamID, Body, ContentType,
// Status for a sent one); ToPhone and the conversation are set by ImportHistory.
type HistoryMessage struct {
	Msg     whatsapp_models.WhatsAppMessage
	At      time.Time
	Inbound bool // the patient wrote it; otherwise the clinic did, from the app
}

// ImportHistory stores items in conv's thread, dated when they were written,
// skipping the ones already stored (Meta may resend a chunk). Unlike live
// messages it never counts as unread, and it only moves the conversation's
// last message / reply window forward, never back. It returns how many
// messages were added.
func ImportHistory(db *gorm.DB, conv *whatsapp_models.WhatsAppConversation, items []HistoryMessage) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	wamIDs := make([]string, 0, len(items))
	for _, it := range items {
		if it.Msg.WamID != "" {
			wamIDs = append(wamIDs, it.Msg.WamID)
		}
	}
	known := map[string]bool{}
	for start := 0; start < len(wamIDs); start += 500 {
		end := min(start+500, len(wamIDs))
		var ids []string
		if err := db.Model(&whatsapp_models.WhatsAppMessage{}).Where("wam_id IN ?", wamIDs[start:end]).Pluck("wam_id", &ids).Error; err != nil {
			return 0, err
		}
		for _, id := range ids {
			known[id] = true
		}
	}
	fresh := make([]HistoryMessage, 0, len(items))
	for _, it := range items {
		if it.Msg.WamID != "" {
			if known[it.Msg.WamID] {
				continue
			}
			known[it.Msg.WamID] = true // a repeat inside the same chunk
		}
		fresh = append(fresh, it)
	}
	if len(fresh) == 0 {
		return 0, nil
	}
	sort.SliceStable(fresh, func(i, j int) bool { return fresh[i].At.Before(fresh[j].At) })

	rows := make([]whatsapp_models.WhatsAppMessage, len(fresh))
	var lastInbound *time.Time
	for i, it := range fresh {
		m := it.Msg
		m.ConversationID = &conv.ID
		m.ToPhone = conv.Phone
		m.PatientID = conv.PatientID
		m.CreatedAt = it.At // the thread is ordered by it
		if it.Inbound {
			m.Direction, m.Kind, m.Status = whatsapp_models.DirectionInbound, whatsapp_models.KindInbound, whatsapp_models.MessageStatusReceived
			at := it.At
			lastInbound = &at
		} else {
			at := it.At
			m.Direction, m.Kind, m.SentAt = whatsapp_models.DirectionOutbound, whatsapp_models.KindApp, &at
			if m.Status == "" {
				m.Status = whatsapp_models.MessageStatusSent
			}
		}
		if m.ContentType == "" {
			m.ContentType = whatsapp_models.ContentText
		}
		rows[i] = m
	}
	last := rows[len(rows)-1]
	added := 0
	err := db.Transaction(func(tx *gorm.DB) error {
		// A chunk delivered twice at once: the unique (tenant_id, wam_id)
		// index skips what the other delivery stored first.
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&rows, 100)
		if res.Error != nil {
			return res.Error
		}
		added = int(res.RowsAffected)
		if added == 0 {
			return nil
		}
		updates := lastMessageUpdates(conv, &last, fresh[len(fresh)-1].At)
		if lastInbound != nil && (conv.LastInboundAt == nil || lastInbound.After(*conv.LastInboundAt)) {
			updates["last_inbound_at"] = *lastInbound
		}
		return applyConversationUpdates(tx, conv, updates)
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}

// lastMessageUpdates moves the conversation's last message to msg, unless a
// later message is already there (a late webhook).
func lastMessageUpdates(conv *whatsapp_models.WhatsAppConversation, msg *whatsapp_models.WhatsAppMessage, at time.Time) map[string]any {
	updates := map[string]any{}
	if conv.LastMessageAt == nil || !at.Before(*conv.LastMessageAt) {
		updates["last_message_at"] = at
		updates["last_message_preview"] = Preview(msg.Body)
		updates["last_direction"] = msg.Direction
		updates["last_content_type"] = msg.ContentType
	}
	return updates
}

// applyConversationUpdates writes updates and reloads conv.
func applyConversationUpdates(tx *gorm.DB, conv *whatsapp_models.WhatsAppConversation, updates map[string]any) error {
	if len(updates) > 0 {
		if err := tx.Model(&whatsapp_models.WhatsAppConversation{}).Where("id = ?", conv.ID).Updates(updates).Error; err != nil {
			return err
		}
	}
	return tx.Where("id = ?", conv.ID).Limit(1).Find(conv).Error
}

// Preview shortens body to PreviewLength runes on one line.
func Preview(body string) string {
	s := strings.Join(strings.Fields(body), " ")
	if utf8.RuneCountInString(s) <= whatsapp_models.PreviewLength {
		return s
	}
	r := []rune(s)
	return string(r[:whatsapp_models.PreviewLength-1]) + "…"
}

// WindowOpen reports whether free text can be sent to conv at now: the
// patient wrote within the last 24 h.
func WindowOpen(conv whatsapp_models.WhatsAppConversation, now time.Time) bool {
	return conv.WindowOpen(now)
}
