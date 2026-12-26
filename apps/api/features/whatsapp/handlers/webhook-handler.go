package whatsapp_handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"pengi-med-saas/core/config"
	"strconv"
	"strings"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantdb"
	"pengi-med-saas/core/whatsapp"
	ai_services "pengi-med-saas/features/ai/services"
	clinical_models "pengi-med-saas/features/clinical/models"
	notifications_models "pengi-med-saas/features/notifications/models"
	whatsapp_models "pengi-med-saas/features/whatsapp/models"
	whatsapp_services "pengi-med-saas/features/whatsapp/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// maxWebhookBody caps what the public webhook reads. Meta's payloads can be up
// to 3 MB (history chunks are the large ones).
const maxWebhookBody = 4 << 20

// Notification types created when a patient answers a reminder.
const (
	NotificationTypeConfirmed = "whatsapp.appointment.confirmed"
	NotificationTypeCancelled = "whatsapp.appointment.cancelled"
)

// CalendarSync mirrors an appointment status change to Google Calendar
// (clinical_handlers.AppointmentHandler implements it).
type CalendarSync interface {
	SyncStatusChange(tenantID uint, appointment *clinical_models.Appointment)
}

// WebhookHandler receives Meta's WhatsApp webhooks. It is public: requests
// are authenticated by the X-Hub-Signature-256 HMAC (META_APP_SECRET), and the
// tenant comes from the receiving phone number id, never from the payload's
// message ids alone.
type WebhookHandler struct {
	db          *gorm.DB
	logger      *zap.Logger
	calendar    CalendarSync
	appSecret   string
	verifyToken string
	now         func() time.Time
	// sender sends the system texts of the consent flow and the assistant's
	// messages; nil disables both.
	sender *whatsapp_services.Sender
	// botRun runs the WhatsApp assistant on inbound messages (bot-reply.go).
	botRun botRunner
}

func NewWebhookHandler(db *gorm.DB, logger *zap.Logger, calendar CalendarSync) *WebhookHandler {
	return &WebhookHandler{
		db: db, logger: logger, calendar: calendar,
		appSecret:   config.Get().MetaAppSecret,
		verifyToken: config.Get().WhatsAppWebhookVerifyToken,
		now:         time.Now,
		botRun:      newBotRunner(),
	}
}

// WithClient enables the free texts the webhook sends on its own (asking for
// WhatsApp consent and confirming it) through client.
func (h *WebhookHandler) WithClient(client *whatsapp.Client) *WebhookHandler {
	if client != nil {
		h.sender = whatsapp_services.NewSender(h.db, h.logger, client)
	}
	return h
}

// WithSecrets overrides the app secret and verify token (tests).
func (h *WebhookHandler) WithSecrets(appSecret, verifyToken string) *WebhookHandler {
	h.appSecret, h.verifyToken = appSecret, verifyToken
	return h
}

// Verify answers Meta's subscription handshake. It must echo hub.challenge as
// plain text, so it writes with c.String instead of the envelope (documented
// exception); refusals still go through envelope.Write.
func (h *WebhookHandler) Verify(c *gin.Context) {
	if h.verifyToken != "" && c.Query("hub.mode") == "subscribe" && c.Query("hub.verify_token") == h.verifyToken {
		c.String(http.StatusOK, c.Query("hub.challenge"))
		return
	}
	envelope.Write(c, envelope.ErrorResponse(http.StatusForbidden, "whatsapp.error.webhook_verify", core_errors.ErrWhatsAppWebhookVerify))
}

// Receive handles an event notification. Once the signature checks out it
// always answers 200, even when an event can't be applied, so Meta doesn't
// retry logical errors; those are logged.
func (h *WebhookHandler) Receive(c *gin.Context) envelope.Response {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxWebhookBody))
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "whatsapp.error.invalid_request", core_errors.ErrWhatsAppInvalidRequest)
	}
	if !whatsapp.VerifySignature(h.appSecret, body, c.GetHeader(whatsapp.SignatureHeader)) {
		h.logger.Warn("whatsapp webhook: invalid signature", zap.Bool("secret_configured", h.appSecret != ""))
		return envelope.ErrorResponse(http.StatusUnauthorized, "whatsapp.error.webhook_signature", core_errors.ErrWhatsAppWebhookSignature)
	}
	var payload whatsapp.WebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		h.logger.Warn("whatsapp webhook: undecodable payload", zap.Error(err))
		return envelope.SuccessResponse(nil, "whatsapp.webhook.received")
	}
	h.Process(payload)
	return envelope.SuccessResponse(nil, "whatsapp.webhook.received")
}

// Process applies every change of a verified payload.
func (h *WebhookHandler) Process(payload whatsapp.WebhookPayload) {
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			switch change.Field {
			case whatsapp.FieldAccountUpdate, whatsapp.FieldAccountReviewUpdate, whatsapp.FieldAccountAlerts:
				// First, and whatever its shape: it is the only trace of why
				// Meta acted on an account.
				h.recordAccountEvent(entry, change)
			}
			if change.DecodeErr != nil {
				h.logger.Warn("whatsapp webhook: undecodable change", zap.String("field", change.Field), zap.Error(change.DecodeErr))
				continue
			}
			switch change.Field {
			case "messages":
				h.processMessages(change.Value)
			case "smb_message_echoes":
				h.processEchoes(change.Value)
			case "history":
				h.processHistory(change.Value)
			case "smb_app_state_sync":
				// Ignored on purpose: the contacts of the clinic's phone (asked
				// for because Meta requires it, see app-data-sync.go) are
				// personal data we have no use for.
			case whatsapp.FieldAccountUpdate:
				h.processAccountUpdate(entry.ID, change.Value)
			case "message_template_status_update":
				h.processTemplateStatus(entry.ID, change.Value)
			}
		}
	}
}

func (h *WebhookHandler) processMessages(v whatsapp.WebhookValue) {
	phoneID := v.Metadata.PhoneNumberID
	if phoneID == "" {
		return
	}
	var account whatsapp_models.WhatsAppAccount
	if err := tenantdb.System(h.db).Where("phone_number_id = ?", phoneID).Limit(1).Find(&account).Error; err != nil {
		h.logger.Error("whatsapp webhook: failed to find account", zap.Error(err))
		return
	}
	if account.ID == 0 {
		h.logger.Info("whatsapp webhook: event for unknown number", zap.String("phone_number_id", phoneID))
		return
	}
	db := tenantdb.ForTenant(h.db, account.TenantID)
	for _, st := range v.Statuses {
		h.applyStatus(db, st)
	}
	for _, m := range v.Messages {
		conv, msg, recorded := h.recordInbound(db, account.TenantID, m)
		if !recorded {
			continue // already processed (Meta retried the webhook)
		}
		if conv != nil {
			whatsapp_services.NotifyInbound(h.db, h.logger, account.TenantID, *conv, msg)
		}
		switch {
		case isReschedule(m.ButtonPayload()):
			h.applyReschedule(db, account, conv, m)
		case isSlotOffer(m.ButtonPayload()):
			h.applySlotOffer(db, account, conv, m)
		case m.ButtonPayload() != "":
			h.applyReply(db, account.TenantID, m)
		case m.OptOutRequested():
			h.applyOptOut(db, account.TenantID, m.From)
		case m.Type == "text" && m.Text != nil && conv != nil:
			// A SÍ answering the consent question is not for the assistant.
			consentAnswer := conv.OptInRequestedAt != nil && whatsapp_services.IsOptInYes(m.Text.Body)
			asked := h.handleConsent(db, account, conv, m.Text.Body)
			// One automatic message per inbound text: the consent question
			// wins, except over an emergency, which always gets its text.
			if !consentAnswer && (!asked || ai_services.BotIsEmergency(m.Text.Body)) {
				h.queueBot(account, *conv, msg)
			}
		case conv != nil && botHandlesType(m.Type):
			h.queueBot(account, *conv, msg) // audio, image...: handed to reception
		}
	}
}

// processEchoes stores the messages the clinic typed in the WhatsApp Business
// app (Coexistence) in the patient's thread, so the inbox shows the whole
// conversation. They are not sent by us: no status, no billing, and the
// assistant stays quiet afterwards (a person is answering).
func (h *WebhookHandler) processEchoes(v whatsapp.WebhookValue) {
	phoneID := v.Metadata.PhoneNumberID
	if phoneID == "" || len(v.MessageEchoes) == 0 {
		return
	}
	var account whatsapp_models.WhatsAppAccount
	if err := tenantdb.System(h.db).Where("phone_number_id = ?", phoneID).Limit(1).Find(&account).Error; err != nil {
		h.logger.Error("whatsapp webhook: failed to find account", zap.Error(err))
		return
	}
	if account.ID == 0 {
		h.logger.Info("whatsapp webhook: echo for unknown number", zap.String("phone_number_id", phoneID))
		return
	}
	db := tenantdb.ForTenant(h.db, account.TenantID)
	for _, m := range v.MessageEchoes {
		phone := inboundPhone(m.To)
		if phone == "" || m.ID == "" {
			continue // the patient's number is not available: nothing to attach it to
		}
		var count int64
		if err := db.Model(&whatsapp_models.WhatsAppMessage{}).Where("wam_id = ?", m.ID).Count(&count).Error; err != nil {
			h.logger.Error("whatsapp webhook: failed to check echo", zap.Error(err))
			continue
		}
		if count > 0 {
			continue // Meta retried, or it is a message we sent ourselves
		}
		at := h.now()
		if ts, err := strconv.ParseInt(m.Timestamp, 10, 64); err == nil {
			at = time.Unix(ts, 0)
		}
		conv, err := whatsapp_services.EnsureConversation(db, account.TenantID, phone, nil)
		if err != nil {
			h.logger.Error("whatsapp webhook: failed to ensure conversation", zap.Uint("tenant_id", account.TenantID), zap.Error(err))
			continue
		}
		contentType, body, _ := inboundContent(m)
		msg := whatsapp_models.WhatsAppMessage{
			TenantID: account.TenantID, Kind: whatsapp_models.KindApp, WamID: m.ID, ToPhone: phone,
			PatientID: conv.PatientID, Status: whatsapp_models.MessageStatusSent, SentAt: &at,
			ContentType: contentType, Body: body,
		}
		// The check above is only an early exit: of two concurrent deliveries
		// the unique (tenant_id, wam_id) index lets one insert.
		err = whatsapp_services.RecordOutbound(db, &conv, &msg, at)
		if err != nil && !errors.Is(err, whatsapp_services.ErrMessageExists) {
			h.logger.Error("whatsapp webhook: failed to record echo", zap.Uint("tenant_id", account.TenantID), zap.Error(err))
		}
	}
}

// processHistory imports the chats the clinic had in the WhatsApp Business
// app (Coexistence), shared in chunks after onboarding. They only fill the
// threads: nothing is counted as unread, the assistant never answers them, no
// STOP / button inside them is acted on, and nobody is notified.
func (h *WebhookHandler) processHistory(v whatsapp.WebhookValue) {
	phoneID := v.Metadata.PhoneNumberID
	if phoneID == "" || len(v.History) == 0 {
		return
	}
	var account whatsapp_models.WhatsAppAccount
	if err := tenantdb.System(h.db).Where("phone_number_id = ?", phoneID).Limit(1).Find(&account).Error; err != nil {
		h.logger.Error("whatsapp webhook: failed to find account", zap.Error(err))
		return
	}
	if account.ID == 0 {
		h.logger.Info("whatsapp webhook: history for unknown number", zap.String("phone_number_id", phoneID))
		return
	}
	db := tenantdb.ForTenant(h.db, account.TenantID)
	business := digitsOnly(v.Metadata.DisplayPhoneNumber)
	patients := whatsapp_services.NewPatientPhones(db)
	for _, chunk := range v.History {
		if len(chunk.Errors) > 0 {
			// The clinic chose not to share it (code 2593109).
			h.logger.Info("whatsapp webhook: history not shared", zap.Uint("tenant_id", account.TenantID), zap.Int("code", chunk.Errors[0].Code))
			continue
		}
		imported := 0
		for _, thread := range chunk.Threads {
			n, err := h.importThread(db, account.TenantID, business, thread, patients)
			if err != nil {
				h.logger.Error("whatsapp webhook: failed to import history thread", zap.Uint("tenant_id", account.TenantID), zap.Error(err))
				continue
			}
			imported += n
		}
		h.logger.Info("whatsapp webhook: history chunk", zap.Uint("tenant_id", account.TenantID),
			zap.Int("phase", chunk.Metadata.Phase), zap.Int("chunk", chunk.Metadata.ChunkOrder),
			zap.Int("progress", chunk.Metadata.Progress), zap.Int("imported", imported))
	}
}

// importThread stores one chat of the history. A message is the clinic's when
// it comes from the business number, the patient's otherwise.
func (h *WebhookHandler) importThread(db *gorm.DB, tenantID uint, business string, thread whatsapp.WebhookThread, patients *whatsapp_services.PatientPhones) (int, error) {
	phone := inboundPhone(thread.ID)
	if phone == "" || len(thread.Messages) == 0 {
		return 0, nil
	}
	items := make([]whatsapp_services.HistoryMessage, 0, len(thread.Messages))
	for _, m := range thread.Messages {
		if m.ID == "" {
			continue
		}
		at := h.now()
		if ts, err := strconv.ParseInt(m.Timestamp, 10, 64); err == nil {
			at = time.Unix(ts, 0)
		}
		contentType, body, _ := inboundContent(m)
		msg := whatsapp_models.WhatsAppMessage{TenantID: tenantID, WamID: m.ID, ContentType: contentType, Body: body}
		inbound := business == "" || digitsOnly(m.From) != business
		if !inbound {
			msg.Status = historyStatus(m)
		}
		items = append(items, whatsapp_services.HistoryMessage{Msg: msg, At: at, Inbound: inbound})
	}
	if len(items) == 0 {
		return 0, nil
	}
	conv, err := whatsapp_services.EnsureConversationIn(db, tenantID, phone, patients)
	if err != nil {
		return 0, err
	}
	return whatsapp_services.ImportHistory(db, &conv, items)
}

// historyStatus maps the delivery state Meta reports for a history message the
// clinic sent.
func historyStatus(m whatsapp.WebhookMessage) string {
	if m.HistoryContext == nil {
		return whatsapp_models.MessageStatusSent
	}
	switch m.HistoryContext.Status {
	case "read", "played":
		return whatsapp_models.MessageStatusRead
	case "delivered":
		return whatsapp_models.MessageStatusDelivered
	case "error":
		return whatsapp_models.MessageStatusFailed
	}
	return whatsapp_models.MessageStatusSent
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// processAccountUpdate follows the link between our app and the number:
// PARTNER_REMOVED (inactivity or the clinic unlinked it) stops sending until
// the clinic connects again; ACCOUNT_RECONNECTED resumes it. Several clinics
// may share a WABA (one number each), so when Meta names the number only
// that clinic's account changes; otherwise every account of the WABA in the
// expected state does. Only a connected account is cut, and only a cut one
// comes back: a rejected token is never revived by a reconnect.
func (h *WebhookHandler) processAccountUpdate(entryID string, v whatsapp.WebhookValue) {
	wabaID := v.WabaInfo.WabaID
	if wabaID == "" {
		wabaID = entryID // ACCOUNT_RECONNECTED carries the WABA id as the entry id
	}
	var from, to string
	switch v.Event {
	case "PARTNER_REMOVED":
		from, to = whatsapp_models.AccountStatusConnected, whatsapp_models.AccountStatusAppDisconnected
	case "ACCOUNT_RECONNECTED":
		from, to = whatsapp_models.AccountStatusAppDisconnected, whatsapp_models.AccountStatusConnected
	default:
		return
	}
	phoneID := v.PhoneNumberID
	if phoneID == "" {
		phoneID = v.Metadata.PhoneNumberID
	}
	if wabaID == "" && phoneID == "" {
		return
	}
	db := tenantdb.System(h.db)
	query := db.Select("id", "display_phone").Where("status = ?", from)
	if wabaID != "" {
		query = query.Where("waba_id = ?", wabaID)
	}
	if phoneID != "" {
		query = query.Where("phone_number_id = ?", phoneID)
	}
	var accounts []whatsapp_models.WhatsAppAccount
	if err := query.Find(&accounts).Error; err != nil {
		h.logger.Error("whatsapp webhook: failed to find accounts for update", zap.String("event", v.Event), zap.Error(err))
		return
	}
	display := digitsOnly(v.PhoneNumber)
	ids := make([]uint, 0, len(accounts))
	for _, acc := range accounts {
		if phoneID == "" && display != "" && digitsOnly(acc.DisplayPhone) != display {
			continue // another clinic's number on the same WABA
		}
		ids = append(ids, acc.ID)
	}
	if len(ids) == 0 {
		return
	}
	// The expected status stays in the WHERE: a token rejected meanwhile wins.
	res := db.Model(&whatsapp_models.WhatsAppAccount{}).Where("id IN ? AND status = ?", ids, from).Update("status", to)
	if res.Error != nil {
		h.logger.Error("whatsapp webhook: failed to update account status", zap.String("event", v.Event), zap.Error(res.Error))
		return
	}
	h.logger.Info("whatsapp webhook: account update", zap.String("event", v.Event), zap.Int64("accounts", res.RowsAffected),
		zap.String("reason", v.DisconnectionInfo.Reason), zap.String("initiated_by", v.DisconnectionInfo.InitiatedBy))
}

// botHandlesType reports whether the assistant reacts to a non-text
// message of type t (with a handoff): not to reactions nor system events.
func botHandlesType(t string) bool {
	switch t {
	case "", "text", "button", "reaction", "system", "request_welcome":
		return false
	}
	return true
}

// recordInbound stores m in the conversation with its sender, creating it,
// and returns both. recorded is false only for a message already stored, so
// the caller skips it; on a storage error it is still true (with a nil
// conversation), so a button tap or STOP is not lost because the inbox
// couldn't record it.
func (h *WebhookHandler) recordInbound(db *gorm.DB, tenantID uint, m whatsapp.WebhookMessage) (conv *whatsapp_models.WhatsAppConversation, msg whatsapp_models.WhatsAppMessage, recorded bool) {
	phone := inboundPhone(m.From)
	if phone == "" {
		return nil, msg, true
	}
	at := h.now()
	if ts, err := strconv.ParseInt(m.Timestamp, 10, 64); err == nil {
		at = time.Unix(ts, 0)
	}
	c, err := whatsapp_services.EnsureConversation(db, tenantID, phone, nil)
	if err != nil {
		h.logger.Error("whatsapp webhook: failed to ensure conversation", zap.Uint("tenant_id", tenantID), zap.Error(err))
		return nil, msg, true
	}
	contentType, body, reply := inboundContent(m)
	msg = whatsapp_models.WhatsAppMessage{
		TenantID: tenantID, WamID: m.ID, ContentType: contentType, Body: body, Reply: reply,
	}
	recorded, err = whatsapp_services.RecordInbound(db, &c, &msg, at)
	if err != nil {
		h.logger.Error("whatsapp webhook: failed to record inbound message", zap.Uint("tenant_id", tenantID), zap.Error(err))
		return nil, msg, true
	}
	return &c, msg, recorded
}

// inboundPhone normalizes the sender ("from", digits without "+").
func inboundPhone(from string) string {
	if from == "" {
		return ""
	}
	if n, err := whatsapp_services.NormalizePhone("+" + from); err == nil {
		return n
	}
	var b strings.Builder
	for _, r := range from {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// inboundContent maps an incoming message to its content type, the text the
// thread shows and, for a template button, the action (confirm / cancel /
// reschedule).
func inboundContent(m whatsapp.WebhookMessage) (contentType, body, reply string) {
	if payload := m.ButtonPayload(); payload != "" {
		action, _, _ := strings.Cut(payload, ":")
		if action != whatsapp_models.ReplyConfirm && action != whatsapp_models.ReplyCancel &&
			action != whatsapp_models.ReplyReschedule && action != whatsapp_models.ReplySlotOffer {
			action = ""
		}
		return whatsapp_models.ContentButton, m.ButtonText(), action
	}
	switch m.Type {
	case "text":
		if m.Text != nil {
			return whatsapp_models.ContentText, m.Text.Body, ""
		}
	case "image":
		return whatsapp_models.ContentImage, m.Caption(), ""
	case "audio", "voice":
		return whatsapp_models.ContentAudio, "", ""
	case "document":
		return whatsapp_models.ContentDocument, m.Caption(), ""
	}
	return whatsapp_models.ContentOther, m.Caption(), ""
}

// applyStatus moves a sent message forward (sent → delivered → read, or failed).
func (h *WebhookHandler) applyStatus(db *gorm.DB, st whatsapp.WebhookStatus) {
	if st.ID == "" {
		return
	}
	var msg whatsapp_models.WhatsAppMessage
	if err := db.Where("wam_id = ? AND direction = ?", st.ID, whatsapp_models.DirectionOutbound).Limit(1).Find(&msg).Error; err != nil || msg.ID == 0 {
		return
	}
	if !whatsapp_models.Advances(msg.Status, st.Status) {
		return
	}
	at := h.now()
	if ts, err := strconv.ParseInt(st.Timestamp, 10, 64); err == nil {
		at = time.Unix(ts, 0)
	}
	updates := map[string]any{"status": st.Status}
	switch st.Status {
	case whatsapp_models.MessageStatusDelivered:
		updates["delivered_at"] = at
	case whatsapp_models.MessageStatusRead:
		updates["read_at"] = at
		if msg.DeliveredAt == nil {
			updates["delivered_at"] = at
		}
	case whatsapp_models.MessageStatusFailed:
		if len(st.Errors) > 0 {
			e := st.Errors[0]
			updates["error_code"] = strconv.Itoa(e.Code)
			detail := strings.TrimSpace(e.Title + ": " + e.ErrorData.Details)
			updates["error_detail"] = strings.TrimSuffix(detail, ":")
		}
	}
	if err := db.Model(&msg).Updates(updates).Error; err != nil {
		h.logger.Error("whatsapp webhook: failed to update status", zap.Uint("message_id", msg.ID), zap.Error(err))
	}
	h.trackPayment(db, msg, st)
}

// trackPayment keeps the account's payment state in step with what Meta says
// about this message: a payment-issue failure flags it, a delivery clears it
// (a send that is merely "accepted" proves nothing about the payment).
func (h *WebhookHandler) trackPayment(db *gorm.DB, msg whatsapp_models.WhatsAppMessage, st whatsapp.WebhookStatus) {
	var next string
	switch st.Status {
	case whatsapp_models.MessageStatusFailed:
		if len(st.Errors) == 0 || st.Errors[0].Code != whatsapp_models.ErrorCodePayment {
			return
		}
		next = whatsapp_models.PaymentStatusNeedsPayment
	case whatsapp_models.MessageStatusDelivered, whatsapp_models.MessageStatusRead:
		next = whatsapp_models.PaymentStatusOK
	default:
		return
	}
	if err := whatsapp_services.SetPaymentStatus(db, next); err != nil {
		h.logger.Error("whatsapp webhook: failed to update payment status", zap.Uint("message_id", msg.ID), zap.Error(err))
	}
}

// applyReply handles a Confirmar/Cancelar tap ("confirm:<id>" / "cancel:<id>").
// The message is looked up in the receiving number's tenant only, so a
// payload can never touch another clinic's appointment, and the reply must
// come from the number the message was sent to (and, when Meta says which
// message was answered, quote that message).
func (h *WebhookHandler) applyReply(db *gorm.DB, tenantID uint, m whatsapp.WebhookMessage) {
	action, rawID, ok := strings.Cut(m.ButtonPayload(), ":")
	if !ok || (action != whatsapp_models.ReplyConfirm && action != whatsapp_models.ReplyCancel) {
		return
	}
	msg, ok := h.answer(db, tenantID, m, rawID, action, "")
	if !ok {
		return
	}
	if msg.AppointmentID == nil {
		return // test message
	}
	h.applyToAppointment(db, tenantID, *msg.AppointmentID, action)
}

// answer marks the message a button reply (payload id rawID) answered with
// action, and returns it; kind, when set, is the only kind accepted. The message is looked up in the receiving number's
// tenant only, the reply must come from the number it was sent to and quote
// it (when Meta says which message was answered); false when any check fails
// or it was answered already (Meta may deliver the same event twice).
func (h *WebhookHandler) answer(db *gorm.DB, tenantID uint, m whatsapp.WebhookMessage, rawID, action, kind string) (whatsapp_models.WhatsAppMessage, bool) {
	var msg whatsapp_models.WhatsAppMessage
	id, err := strconv.ParseUint(rawID, 10, 64)
	if err != nil {
		return msg, false
	}
	if err := db.Where("id = ?", id).Limit(1).Find(&msg).Error; err != nil || msg.ID == 0 {
		h.logger.Info("whatsapp webhook: reply to unknown message", zap.Uint("tenant_id", tenantID), zap.Uint64("message_id", id))
		return msg, false
	}
	if msg.Status == whatsapp_models.MessageStatusReplied || (kind != "" && msg.Kind != kind) {
		return msg, false
	}
	if from, err := whatsapp_services.NormalizePhone("+" + m.From); err != nil || from != msg.ToPhone {
		h.logger.Warn("whatsapp webhook: reply from a number the message was not sent to",
			zap.Uint("tenant_id", tenantID), zap.Uint("message_id", msg.ID))
		return msg, false
	}
	if m.Context != nil && m.Context.ID != "" && m.Context.ID != msg.WamID {
		h.logger.Warn("whatsapp webhook: reply quotes another message",
			zap.Uint("tenant_id", tenantID), zap.Uint("message_id", msg.ID))
		return msg, false
	}
	// Claimed with the status in the WHERE: of two concurrent deliveries of
	// the same event, only one goes on.
	res := db.Model(&whatsapp_models.WhatsAppMessage{}).
		Where("id = ? AND status <> ?", msg.ID, whatsapp_models.MessageStatusReplied).
		Updates(map[string]any{"status": whatsapp_models.MessageStatusReplied, "reply": action, "replied_at": h.now()})
	if res.Error != nil {
		h.logger.Error("whatsapp webhook: failed to mark reply", zap.Uint("message_id", msg.ID), zap.Error(res.Error))
		return msg, false
	}
	return msg, res.RowsAffected == 1
}

// applyOptOut withdraws WhatsApp consent from every patient of the tenant
// whose phone normalizes to the sender's number. Patients who had not consented
// yet are marked too: STOP may be their answer to the consent question.
func (h *WebhookHandler) applyOptOut(db *gorm.DB, tenantID uint, rawFrom string) {
	from, err := whatsapp_services.NormalizePhone("+" + rawFrom)
	if err != nil {
		return
	}
	patients, err := whatsapp_services.PatientsByPhone(db, from)
	if err != nil {
		h.logger.Error("whatsapp webhook: failed to load patients for opt-out", zap.Uint("tenant_id", tenantID), zap.Error(err))
		return
	}
	var ids []uint
	for _, p := range patients {
		if p.WhatsAppOptIn || p.WhatsAppOptInSource != clinical_models.WhatsAppOptInSourceStop {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	if err := db.Model(&clinical_models.Patient{}).Where("id IN ?", ids).
		Updates(map[string]any{"whatsapp_opt_in": false, "whatsapp_opt_in_at": h.now(), "whatsapp_opt_in_source": clinical_models.WhatsAppOptInSourceStop}).Error; err != nil {
		h.logger.Error("whatsapp webhook: failed to apply opt-out", zap.Uint("tenant_id", tenantID), zap.Error(err))
		return
	}
	h.logger.Info("whatsapp webhook: patients opted out", zap.Uint("tenant_id", tenantID), zap.Int("count", len(ids)))
}

// applyToAppointment confirms a scheduled appointment, or cancels one that is
// still scheduled or confirmed; any later status (arrived, completed,
// cancelled) is left alone.
func (h *WebhookHandler) applyToAppointment(db *gorm.DB, tenantID uint, apptID uint, action string) {
	from := []string{whatsapp_services.AppointmentScheduled}
	to := whatsapp_services.AppointmentConfirmed
	if action == whatsapp_models.ReplyCancel {
		from = append(from, whatsapp_services.AppointmentConfirmed)
		to = whatsapp_services.AppointmentCancelled
	}
	res := db.Model(&clinical_models.Appointment{}).Where("id = ? AND status IN ?", apptID, from).Update("status", to)
	if res.Error != nil {
		h.logger.Error("whatsapp webhook: failed to update appointment", zap.Uint("appointment_id", apptID), zap.Error(res.Error))
		return
	}
	if res.RowsAffected == 0 {
		return
	}
	var appt clinical_models.Appointment
	if err := db.Preload("Patient").Where("id = ?", apptID).Limit(1).Find(&appt).Error; err != nil || appt.ID == 0 {
		return
	}
	if h.calendar != nil {
		go h.calendar.SyncStatusChange(tenantID, &appt)
	}
	h.notify(tenantID, appt, action)
	if action == whatsapp_models.ReplyCancel {
		// It was scheduled or confirmed: its slot is free for the waitlist.
		h.slotsFreed().AppointmentFreed(tenantID, appt)
	}
}

// notify tells every member of the clinic that the patient answered.
func (h *WebhookHandler) notify(tenantID uint, appt clinical_models.Appointment, action string) {
	var userIDs []uint
	err := tenantdb.System(h.db).Table("environments AS e").
		Distinct("e.user_id").
		Joins("JOIN companies AS c ON c.id = e.company_id AND c.deleted_at IS NULL").
		Where("c.tenant_id = ? AND e.deleted_at IS NULL", tenantID).
		Pluck("e.user_id", &userIDs).Error
	if err != nil {
		h.logger.Error("whatsapp webhook: failed to resolve recipients", zap.Error(err))
		return
	}
	if len(userIDs) == 0 {
		return
	}
	notifType, key := NotificationTypeConfirmed, "notification.whatsapp.appointment.confirmed"
	if action == whatsapp_models.ReplyCancel {
		notifType, key = NotificationTypeCancelled, "notification.whatsapp.appointment.cancelled"
	}
	loc := whatsapp_services.ClinicLocation()
	date := appt.Date.In(loc).Format("2006-01-02")
	if start, err := whatsapp_services.AppointmentStart(appt, loc); err == nil {
		date = start.Format("2006-01-02")
	}
	params, _ := json.Marshal(map[string]string{
		"patient_name": strings.TrimSpace(appt.Patient.FirstName + " " + appt.Patient.LastName),
		"date":         date,
		"time":         appt.StartTime,
	})
	level := notifications_models.NotificationLevelInfo
	rows := make([]notifications_models.Notification, 0, len(userIDs))
	for _, uid := range userIDs {
		rows = append(rows, notifications_models.Notification{
			TenantID: tenantID, UserID: uid, Type: notifType, ResourceType: "appointment", ResourceID: appt.ID,
			MessageKey: key, Params: params, ActionURL: "/clinical/appointments", Level: level,
		})
	}
	// One-off events (the appointment changes status once), so no dedupe:
	// notifications_service.CreateIfNotExists dedupes per resource across
	// users and would notify only the first member.
	if err := tenantdb.ForTenant(h.db, tenantID).Create(&rows).Error; err != nil {
		h.logger.Error("whatsapp webhook: failed to create notifications", zap.Error(err))
	}
}

// processTemplateStatus stores a review decision on a catalog template, for
// every tenant connected to the WABA; the reminder's is also mirrored on the
// account.
func (h *WebhookHandler) processTemplateStatus(wabaID string, v whatsapp.WebhookValue) {
	spec, ok := whatsapp_services.FindTemplate(v.MessageTemplateName)
	if wabaID == "" || v.Event == "" || !ok {
		return
	}
	if v.MessageTemplateLanguage != "" && v.MessageTemplateLanguage != spec.Definition.Language {
		return
	}
	var accounts []whatsapp_models.WhatsAppAccount
	if err := tenantdb.System(h.db).Select("id", "tenant_id").Where("waba_id = ?", wabaID).Find(&accounts).Error; err != nil {
		h.logger.Error("whatsapp webhook: failed to find accounts of waba", zap.String("waba_id", wabaID), zap.Error(err))
		return
	}
	for _, acc := range accounts {
		db := tenantdb.ForTenant(h.db, acc.TenantID)
		if err := whatsapp_services.SetTemplateStatus(db, acc.TenantID, spec.Definition.Name, v.Event, v.Reason); err != nil {
			h.logger.Error("whatsapp webhook: failed to store template status", zap.Uint("tenant_id", acc.TenantID), zap.Error(err))
		}
		if spec.Definition.Name != whatsapp_models.ReminderTemplate {
			continue
		}
		if err := db.Model(&whatsapp_models.WhatsAppAccount{}).Where("id = ?", acc.ID).
			Updates(map[string]any{"template_status": v.Event, "template_reason": v.Reason}).Error; err != nil {
			h.logger.Error("whatsapp webhook: failed to store reminder template status", zap.Uint("tenant_id", acc.TenantID), zap.Error(err))
		}
	}
}
