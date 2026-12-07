import { test } from "node:test";
import assert from "node:assert/strict";
import {
  getPresetRange,
  localRangeToIso,
  mergeHistoryPages,
  toLocalDateTimeInput,
} from "./history-model.js";
const point = (id, minute) => ({
  id,
  timestamp: `2026-10-17T12:${minute}:00Z`,
  latitude: 0,
  longitude: 36,
  speed: 0,
});
test("older pages merge into chronological replay without duplicate boundary fixes", () => {
  const result = mergeHistoryPages(
    [point("c", "03"), point("d", "04")],
    [point("c", "03"), point("a", "01"), point("b", "02")],
  );
  assert.deepEqual(
    result.map((p) => p.id),
    ["a", "b", "c", "d"],
  );
});
test("invalid positions cannot crash replay and absent speed remains usable", () => {
  const result = mergeHistoryPages(
    [],
    [
      { ...point("a", "01"), speed: null },
      { ...point("b", "02"), latitude: NaN },
    ],
  );
  assert.equal(result.length, 1);
  assert.equal(result[0].speed, 0);
});
test("local datetime-local formatting and ISO conversion preserve local wall-clock time", () => {
  const start = new Date(2026, 9, 17, 9, 0, 0);
  const end = new Date(2026, 9, 17, 10, 0, 0);
  const startInput = toLocalDateTimeInput(start);
  const endInput = toLocalDateTimeInput(end);
  assert.equal(startInput, "2026-10-17T09:00");
  assert.equal(endInput, "2026-10-17T10:00");
  const [fromIso, toIso] = localRangeToIso(startInput, endInput);
  assert.equal(fromIso, start.toISOString());
  assert.equal(toIso, end.toISOString());

  const preset = getPresetRange("1h", end);
  const [presetFromIso, presetToIso] = localRangeToIso(preset.from, preset.to);
  assert.equal(new Date(presetFromIso).getHours(), 9);
  assert.equal(
    new Date(presetToIso).getTime() - new Date(presetFromIso).getTime(),
    61 * 60000,
  );
  assert.throws(() => localRangeToIso(endInput, startInput), /before end time/);
});
