function run(input, host) {
  const text = input.text.trim();
  if (!text) throw new Error("Select a passage to read");
  const speed = Number.isFinite(input.speed) ? Math.max(0.5, Math.min(input.speed, 2)) : 1;
  return host.synthesizeLocal({ engine: "kokoro", text, speed });
}
