import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";

type PatientSortValue =
	| "created_at_desc"
	| "created_at_asc"
	| "last_name_asc"
	| "last_name_desc";

interface ClinicalListState {
	patientSortValue: PatientSortValue;
	setPatientSortValue: (value: PatientSortValue) => void;
	/**
	 * Where the user left the patient list, so going back to it keeps the
	 * search and page. In memory only: a search is usually a patient's name, so
	 * it must not reach the URL or localStorage.
	 */
	patientSearch: string;
	setPatientSearch: (value: string) => void;
	patientPage: number;
	setPatientPage: (value: number) => void;
	/** Bumped to make the patient list refetch (not persisted). */
	patientListVersion: number;
	refreshPatientList: () => void;
}

export const useClinicalListStore = create<ClinicalListState>()(
	persist(
		(set) => ({
			patientSortValue: "created_at_desc",
			setPatientSortValue: (value) => set({ patientSortValue: value }),
			patientSearch: "",
			setPatientSearch: (value) => set({ patientSearch: value }),
			patientPage: 1,
			setPatientPage: (value) => set({ patientPage: value }),
			patientListVersion: 0,
			refreshPatientList: () =>
				set((s) => ({ patientListVersion: s.patientListVersion + 1 })),
		}),
		{
			name: "clinical-list-storage",
			storage: createJSONStorage(() => localStorage),
			partialize: (s) => ({ patientSortValue: s.patientSortValue }),
		},
	),
);
