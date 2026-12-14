interface OpenAPIRenderContext {
  html: string;
  theme: string;
}

interface ScalarRuntime {
  createApiReference(target: string, options: Record<string, unknown>): unknown;
}

const host = globalThis as typeof globalThis & {
  Scalar?: ScalarRuntime;
  kumbukaPlugin?: {
    render(root: HTMLElement, context: OpenAPIRenderContext): Promise<void>;
  };
};

// rejectNetwork makes all Scalar-mediated requests fail closed, independently of the sandbox CSP.
function rejectNetwork(): Promise<Response> {
  return Promise.reject(
    new Error("Network requests are disabled in OpenAPI references"),
  );
}

// readSpecification extracts only validated, inert JSON from the host fallback.
function readSpecification(html: string): string {
  const document = new DOMParser().parseFromString(html, "text/html");
  const source = document
    .querySelector(".openapi-source")
    ?.getAttribute("data-kumbuka-payload");
  if (!source) throw new Error("Missing OpenAPI specification");
  const bytes = Uint8Array.from(atob(source), (character) =>
    character.charCodeAt(0),
  );
  const json = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  if (bytes.length > 262144)
    throw new Error("Specification exceeds size limit");
  validateOfflineDocument(JSON.parse(json));
  return json;
}

// validateOfflineDocument also rejects external references in hand-authored browser markers.
function validateOfflineDocument(document: unknown): void {
  if (!document || typeof document !== "object" || Array.isArray(document)) {
    throw new Error("Invalid OpenAPI document");
  }
  const version = (document as Record<string, unknown>).openapi;
  if (typeof version !== "string" || !/^3\.[01]\.\d+$/.test(version)) {
    throw new Error("Unsupported OpenAPI version");
  }
  const pending: unknown[] = [document];
  let count = 0;
  while (pending.length) {
    if (++count > 25000) throw new Error("Specification exceeds node limit");
    const value = pending.pop();
    if (Array.isArray(value)) {
      pending.push(...value);
    } else if (value && typeof value === "object") {
      for (const [key, child] of Object.entries(value)) {
        if (key === "$id" || key === "externalValue")
          throw new Error("External references are disabled");
        if (
          ["$ref", "$dynamicRef", "$recursiveRef", "operationRef"].includes(
            key,
          ) &&
          (typeof child !== "string" || !child.startsWith("#"))
        ) {
          throw new Error("External references are disabled");
        }
        pending.push(child);
      }
    }
  }
}

// render creates a read-only reference inside the existing opaque plugin frame.
async function render(
  root: HTMLElement,
  context: OpenAPIRenderContext,
): Promise<void> {
  if (typeof host.Scalar?.createApiReference !== "function") {
    throw new Error("Missing bundled Scalar renderer");
  }
  const content = readSpecification(context.html);
  const reference = document.createElement("div");
  reference.id = "kumbuka-openapi-reference";
  root.replaceChildren(reference);
  host.Scalar.createApiReference("#kumbuka-openapi-reference", {
    content,
    layout: "modern",
    forceDarkModeState: context.theme === "dark" ? "dark" : "light",
    hideDarkModeToggle: true,
    hideClientButton: true,
    hideTestRequestButton: true,
    documentDownloadType: "none",
    showDeveloperTools: "never",
    persistAuth: false,
    persistSelectedClient: false,
    telemetry: false,
    agent: { disabled: true },
    withDefaultFonts: false,
    customFetch: rejectNetwork,
  });
}

host.kumbukaPlugin = { render };
