// Keep existing browser preferences while FLYX-BBLB uses its new keys.
function legacyKeys(key: string): string[] {
  if (key.startsWith("flyx-bblb:")) {
    const suffix = key.slice("flyx-bblb".length);

    return [`flyx${suffix}`, `flvx${suffix}`];
  }
  if (key.startsWith("flyx_bblb_")) {
    const suffix = key.slice("flyx_bblb_".length);

    return [`flyx_${suffix}`, `flvx_${suffix}`];
  }

  return [];
}

export function getStoredValue(storage: Storage, key: string): string | null {
  const value = storage.getItem(key);

  if (value !== null) return value;

  for (const legacy of legacyKeys(key)) {
    const saved = storage.getItem(legacy);

    if (saved === null) continue;
    try {
      storage.setItem(key, saved);
    } catch {
      // Reading a saved preference must work even when storage is full.
    }

    return saved;
  }

  return null;
}

export function setStoredValue(storage: Storage, key: string, value: string) {
  storage.setItem(key, value);
}

export function removeStoredValue(storage: Storage, key: string) {
  storage.removeItem(key);
  for (const legacy of legacyKeys(key)) storage.removeItem(legacy);
}
