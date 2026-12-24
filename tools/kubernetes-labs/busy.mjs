export async function withBusyState(action, onBusyChange) {
  onBusyChange(true);
  try { return await action(); }
  finally { onBusyChange(false); }
}
