import assert from "node:assert/strict";
import test from "node:test";
import { amount, target } from "../frontend/src/utils/format.ts";

test("format exact balances without floating-point rounding", () => {
  assert.equal(amount("9007199254740993"), "9,007,199,254.740993");
  assert.equal(amount("18446744073709551615", 0), "18,446,744,073,709,551,615");
  assert.equal(amount("18446744073709551615", 19), "1.8446744073709551615");
  assert.equal(amount("0001", 6), "0.000001");
});

test("reject invalid numeric search terms and amounts", () => {
  assert.equal(target("18446744073709551615"),"number");
  for (const value of ["0".repeat(21),"18446744073709551616", "-1", "1.2", "1e2", ""]) {
    assert.equal(target(value), "");
    assert.equal(amount(value), "—");
  }
  for (const decimals of [-1, 0.5, 20]) {
    assert.equal(amount("1", decimals), "—");
  }
});
