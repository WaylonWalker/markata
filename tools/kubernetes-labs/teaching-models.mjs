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

export function jobBatch(inputs, existing) {
  if (!Array.isArray(inputs) || !inputs.length) throw new TypeError("Expected a nonempty Job batch");
  if (existing.size + inputs.length > teachingLimits.models) throw new RangeError("Teaching model creation budget exceeded");
  const names = new Set(existing.keys());
  const batch = inputs.map(input => {
    if (!input || Object.getPrototypeOf(input) !== Object.prototype
        || Object.keys(input).some(key => !["name", "completions", "parallelism", "backoffLimit", "outcome"].includes(key))) {
      throw new TypeError("Unsupported Job fields");
    }
    const { name, completions, parallelism, backoffLimit, outcome } = input;
    if (typeof name !== "string" || !/^[a-z][a-z0-9-]{0,30}[a-z0-9]$|^[a-z]$/.test(name)
        || names.has(name)) throw new TypeError("Expected a unique generic Job DNS name");
    if (!Number.isInteger(completions) || completions < 1 || completions > 4
        || !Number.isInteger(parallelism) || parallelism < 1 || parallelism > 2 || parallelism > completions
        || !Number.isInteger(backoffLimit) || backoffLimit < 0 || backoffLimit > 5) {
      throw new RangeError("Job completions, parallelism or backoffLimit exceeds the teaching budget");
    }
    if (!["success", "failure"].includes(outcome)) throw new TypeError("Unsupported Job outcome");
    names.add(name);
    return { apiVersion: teachingVersion, kind: "Job", name, ...modelProvenance,
      completions, parallelism, backoffLimit, outcome,
      status: { ...modelProvenance, phase: "Pending", active: 0, succeeded: 0, failed: 0, conditions: [] } };
  });
  if ([...existing.values(), ...batch].reduce((sum, model) => sum + model.completions + model.backoffLimit, 0)
      > teachingLimits.creations) throw new RangeError("Teaching native creation budget exceeded");
  return batch;
}

export function jobPod(model, attempt) {
  return { apiVersion: "v1", kind: "Pod",
    metadata: { name: `teaching-${model.name}-${attempt}`, namespace: "default",
      labels: { "teaching.markata.dev/profile": "job-v1" } },
    spec: { restartPolicy: "Never",
      containers: [{ name: "task", image: `markata/finite-${model.outcome}:1.0` }] } };
}

export function jobStatus(model, records) {
  const succeeded = records.filter(record => record.phase === "Succeeded").length;
  const failed = records.filter(record => record.phase === "Failed").length;
  const active = records.filter(record => !["Succeeded", "Failed", "Missing"].includes(record.phase)).length;
  const phase = failed > model.backoffLimit ? "Failed" : succeeded >= model.completions ? "Complete" : "Running";
  return { ...modelProvenance, phase, succeeded, failed, active,
    conditions: ["Complete", "Failed"].includes(phase)
      ? [{ ...modelProvenance, type: phase, status: "True" }] : [] };
}

export function cronMinutes(schedule) {
  if (typeof schedule !== "string" || !/^(\*|\*\/[1-9][0-9]?|(?:0|[1-9][0-9]?)(?:,(?:0|[1-9][0-9]?))*) \* \* \* \*$/.test(schedule)) {
    throw new TypeError("Unsupported UTC minute schedule");
  }
  const minute = schedule.split(" ")[0];
  if (minute === "*") return Array.from({ length: 60 }, (_, i) => i);
  if (minute.startsWith("*/")) {
    const step = Number(minute.slice(2));
    if (step > 59) throw new RangeError("Unsupported UTC minute schedule");
    return Array.from({ length: Math.ceil(60 / step) }, (_, i) => i * step);
  }
  const minutes = minute.split(",").map(Number);
  if (minutes.some((value, i) => value > 59 || (i > 0 && value <= minutes[i - 1]))) {
    throw new RangeError("Unsupported UTC minute schedule");
  }
  return minutes;
}

export function nextCronBoundary(minutes, now) {
  const nextMinute = Math.floor(now / 60000) + 1;
  const minuteOfHour = ((nextMinute % 60) + 60) % 60;
  const selected = minutes.find(minute => minute >= minuteOfHour);
  return (nextMinute + (selected === undefined ? 60 - minuteOfHour + minutes[0] : selected - minuteOfHour)) * 60000;
}

export function cronBatch(inputs, existing, now) {
  if (!Array.isArray(inputs) || !inputs.length) throw new TypeError("Expected a nonempty CronJob batch");
  const names = new Set(existing.keys());
  const batch = inputs.map(input => {
    const keys = ["name", "schedule", "suspend", "concurrencyPolicy", "startingDeadlineSeconds",
      "maxMissedRuns", "maxRuns", "successfulJobsHistoryLimit", "failedJobsHistoryLimit", "job"];
    if (!input || Object.getPrototypeOf(input) !== Object.prototype
        || Object.keys(input).some(key => !keys.includes(key))) throw new TypeError("Unsupported CronJob fields");
    const { name, schedule, suspend, concurrencyPolicy, job, ...limits } = input;
    cronMinutes(schedule);
    if (typeof suspend !== "boolean" || concurrencyPolicy !== "Forbid") throw new TypeError("Unsupported CronJob policy");
    if (!job || Object.getPrototypeOf(job) !== Object.prototype || Object.hasOwn(job, "name")) {
      throw new TypeError("Unsupported CronJob Job template");
    }
    const template = jobBatch([{ ...job, name }], new Map())[0];
    if (names.has(name)) throw new TypeError("Duplicate teaching identity");
    names.add(name);
    for (const [key, min, max] of [["startingDeadlineSeconds", 0, 120], ["maxMissedRuns", 1, 2],
      ["maxRuns", 1, 5], ["successfulJobsHistoryLimit", 0, 5], ["failedJobsHistoryLimit", 0, 5]]) {
      if (!Number.isInteger(limits[key]) || limits[key] < min || limits[key] > max) {
        throw new RangeError(`CronJob ${key} exceeds the teaching budget`);
      }
    }
    return { apiVersion: teachingVersion, kind: "CronJob", name, schedule, suspend, concurrencyPolicy,
      ...limits, job: { completions: template.completions, parallelism: template.parallelism,
        backoffLimit: template.backoffLimit, outcome: template.outcome },
      ...modelProvenance, processedThroughMs: now, decisions: [],
      status: { ...modelProvenance, created: 0, skipped: 0, missed: 0, expired: 0, trimmed: 0 } };
  });
  const all = [...existing.values(), ...batch];
  if (all.reduce((sum, model) => sum + 1 + model.maxRuns, 0) > teachingLimits.models
      || all.reduce((sum, model) => sum + model.maxRuns * (model.job.completions + model.job.backoffLimit), 0)
        > teachingLimits.creations) throw new RangeError("CronJob reservation budget exceeded");
  return batch;
}
