const months = ["jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"];

export function parseUsageReset(text?: string, asOf?: string): Date | undefined {
  // Claude /usage reports a UTC month and day without a year.
  const match = text?.match(/^([a-z]{3})\s+(\d{1,2}),\s+(\d{1,2})(?::([0-5]\d))?\s*(am|pm)\s*\(UTC\)$/i);
  const reference = asOf ? new Date(asOf) : new Date();
  if (!match || !Number.isFinite(reference.getTime())) return undefined;
  const [, monthName, dayText, hourText, minuteText, period] = match;
  const month = months.indexOf(monthName.toLowerCase());
  const day = Number(dayText);
  const hour = Number(hourText);
  if (month < 0 || day < 1 || day > 31 || hour < 1 || hour > 12) return undefined;
  const hourUTC = hour % 12 + (period.toLowerCase() === "pm" ? 12 : 0);
  const year = reference.getUTCFullYear();
  // Use the snapshot time, so cached December/January readings keep their year.
  const candidates = [year, year - 1, year + 1]
    .map((candidate) => new Date(Date.UTC(candidate, month, day, hourUTC, Number(minuteText ?? 0))))
    .filter((candidate) => candidate.getUTCMonth() === month)
    .sort((a, b) => Math.abs(a.getTime() - reference.getTime()) - Math.abs(b.getTime() - reference.getTime()));
  return candidates[0];
}
