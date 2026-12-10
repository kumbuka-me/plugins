import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import vm from "node:vm";

const source = await readFile(
  new URL("../../openapi/storage.js", import.meta.url),
  "utf8",
);
function frame() {
  const context = vm.createContext({});
  for (const name of ["localStorage", "sessionStorage"]) {
    Object.defineProperty(context, name, {
      configurable: true,
      get() {
        throw new Error("Native storage must never be accessed");
      },
    });
  }
  vm.runInContext(source, context);
  return context;
}

test("OpenAPI storage works with inaccessible native storage", () => {
  const { localStorage: storage, sessionStorage } = frame();
  assert.equal(storage.getItem("missing"), null);
  storage.setItem("colorMode", "dark");
  storage.setItem(12, 34);
  assert.equal(storage.getItem(12), "34");
  assert.equal(storage.length, 2);
  assert.equal(storage.key(0), "colorMode");
  assert.equal(storage.key(9), null);
  storage.setItem("colorMode", "light");
  assert.equal(storage.length, 2);
  assert.equal(storage.getItem("colorMode"), "light");
  assert.equal(sessionStorage.getItem("colorMode"), null);
  storage.removeItem(12);
  assert.equal(storage.length, 1);
  storage.clear();
  assert.equal(storage.length, 0);
});

test("OpenAPI storage is not shared across frame lifetimes", () => {
  frame().localStorage.setItem("credential", "test-only");
  assert.equal(frame().localStorage.getItem("credential"), null);
});
