import React, { createContext, useCallback, useContext, useMemo, useState } from 'react';
import { createPortal } from 'react-dom';

/** Places in the navbar a page can fill: a search box, and how fresh its data is. */
type SlotName = 'search' | 'status';
type Slots = Partial<Record<SlotName, HTMLElement>>;

const NavSlotsContext = createContext<{ slots: Slots; register: (name: SlotName, el: HTMLElement | null) => void }>({
  slots: {},
  register: () => {},
});

export function NavSlotsProvider({ children }: { children: React.ReactNode }) {
  const [slots, setSlots] = useState<Slots>({});
  const register = useCallback((name: SlotName, el: HTMLElement | null) => {
    setSlots(prev => (prev[name] === (el ?? undefined) ? prev : { ...prev, [name]: el ?? undefined }));
  }, []);
  const value = useMemo(() => ({ slots, register }), [slots, register]);
  return <NavSlotsContext.Provider value={value}>{children}</NavSlotsContext.Provider>;
}

/** The ref that makes an element the navbar's slot. */
export function useNavSlotRef(name: SlotName) {
  const { register } = useContext(NavSlotsContext);
  return useCallback((el: HTMLElement | null) => register(name, el), [register, name]);
}

/** Puts its children in the navbar's slot, or where it stands when there is no navbar. */
export function NavSlot({ name, children }: { name: SlotName; children: React.ReactNode }) {
  const el = useContext(NavSlotsContext).slots[name];
  return el ? createPortal(children, el) : <>{children}</>;
}
