export const teachingVersion = "teaching.markata.dev/v1alpha1";
export const teachingLimits = Object.freeze({
  models: 6, creations: 6, bytes: 32768, snapshotBytes: 16384,
  work: 64, stepWork: 8, simulatedMs: 120000,
});
export const modelProvenance = Object.freeze({
  provenance: "markata-model", label: "Markata teaching model",
});

export function frozen(value) {
  if (Array.isArray(value)) return Object.freeze(value.map(frozen));
  if (value && typeof value === "object") {
    return Object.freeze(Object.fromEntries(Object.entries(value).map(([key, item]) => [key, frozen(item)])));
  }
  return value;
}

export function byteSize(value) {
  return new TextEncoder().encode(JSON.stringify(value)).length;
}

export function admitBytes(value, limit = teachingLimits.bytes) {
  const bytes = byteSize(value);
  if (bytes > limit) throw new RangeError(`Teaching byte budget exceeded: ${bytes} > ${limit}`);
  return bytes;
}

export function markerBatch(inputs, existing, now) {
  if (!Array.isArray(inputs) || inputs.length === 0) throw new TypeError("Expected a nonempty marker batch");
  if (existing.size + inputs.length > teachingLimits.models) throw new RangeError("Teaching model creation budget exceeded");
  const names = new Set(existing.keys());
  return inputs.map(input => {
    if (!input || Object.getPrototypeOf(input) !== Object.prototype
        || Object.keys(input).some(key => !["name", "delayMs"].includes(key))) {
      throw new TypeError("Unsupported marker fields");
    }
    const { name, delayMs } = input;
    if (typeof name !== "string" || !/^[a-z][a-z0-9-]{0,30}[a-z0-9]$|^[a-z]$/.test(name)) {
      throw new TypeError("Expected a generic marker DNS name of at most 32 characters");
    }
    if (names.has(name)) throw new TypeError("Duplicate teaching identity");
    if (!Number.isInteger(delayMs) || delayMs < 1 || delayMs > teachingLimits.simulatedMs - now) {
      throw new RangeError("Marker delay exceeds the simulated time budget");
    }
    names.add(name);
    return {
      apiVersion: teachingVersion, kind: "Marker", name, ...modelProvenance,
      dueMs: now + delayMs,
      status: { ...modelProvenance, phase: "Pending" },
    };
  });
}

export function markerPod(model) {
  return {
    apiVersion: "v1", kind: "Pod",
    metadata: { name: `teaching-${model.name}`, namespace: "default",
      labels: { "teaching.markata.dev/profile": "marker-v1" } },
    spec: { containers: [{ name: "marker", image: "markata/http:1.0" }] },
  };
}
