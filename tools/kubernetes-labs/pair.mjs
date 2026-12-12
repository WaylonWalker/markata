export async function allSettledOrThrow(promises) {
  const results = await Promise.allSettled(promises);
  const failures = results.filter(result => result.status === "rejected").map(result => result.reason);
  if (failures.length === 1) throw failures[0];
  if (failures.length > 1) throw new AggregateError(failures, "Paired cluster operation failed");
  return results.map(result => result.value);
}
