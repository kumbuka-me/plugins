// Scalar reads browser storage while its bundle initializes, before render options
// are available. Keep those preferences inside this frame's lifetime only, even
// when the bundle is tested outside an opaque sandbox. Never read native storage.
(() => {
  function memoryStorage() {
    const values = new Map();
    return {
      get length() {
        return values.size;
      },
      key(index) {
        return Array.from(values.keys())[Number(index) >>> 0] ?? null;
      },
      getItem(key) {
        return values.get(String(key)) ?? null;
      },
      setItem(key, value) {
        values.set(String(key), String(value));
      },
      removeItem(key) {
        values.delete(String(key));
      },
      clear() {
        values.clear();
      },
    };
  }
  for (const name of ["localStorage", "sessionStorage"]) {
    Object.defineProperty(globalThis, name, {
      value: memoryStorage(),
      configurable: true,
    });
  }
})();
