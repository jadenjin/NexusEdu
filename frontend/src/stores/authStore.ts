import { create } from 'zustand';
import type { Dictionaries, UserRole } from '../types/api';
import { api } from '../api/client';

interface RoleState {
  role: UserRole;
  dictionaries: Dictionaries;
  setRole: (role: UserRole) => void;
  loadDictionaries: () => Promise<void>;
}

const initialRole = (() => {
  const saved = localStorage.getItem('nexusedu_role');
  if (saved === 'admin' || saved === 'teacher' || saved === 'consultant') return saved;
  return 'admin' as UserRole;
})();

export const useAuthStore = create<RoleState>((set) => ({
  role: initialRole,
  dictionaries: { campuses: [], grades: [], subjects: [], class_types: [] },

  setRole: (role) => {
    localStorage.setItem('nexusedu_role', role);
    set({ role });
  },

  loadDictionaries: async () => {
    const dict = await api.dictionaries();
    set({ dictionaries: dict });
  },
}));
