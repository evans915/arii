import assert from "node:assert/strict";
import test from "node:test";
import { combatantNames, initiativeRequest, nextUp } from "../src/combat";
import { askRequest, buildRequest, critical, damageRequest, moveKeepRule, parseBonus, parseRoll } from "../src/dice";
import { notation } from "../src/notation";
import { loadPresets } from "../src/presets";
import { canChange, dieValues, isAdded, mergeHistory, naturalD20, plainTotal, wasChanged } from "../src/rolls";

const typed = (text, mode = "normal") => {
  const { pool, modifier, floor } = parseRoll(text);
  return buildRequest(pool, modifier, mode, floor);
};

test("typed rolls", () => {
  for (const [text, want] of [
    ["d20", "1d20"],
    ["1d20+5", "1d20 + 5"],
    ["  1D20  +  5 ", "1d20 + 5"],
    ["1d20 - 2 + 5", "1d20 + 3"],
    ["1d20 + 5 - 5", "1d20"],
    ["1d20 − 1", "1d20 − 1"],
    ["2d20kh1 + 1d4 + 5", "2d20kh1 + 1d4 + 5"],
    ["1d20adv + 1d4 + 5", "2d20kh1 + 1d4 + 5"],
    ["d20dis - 1d4", "2d20kl1 − 1d4"],
    ["2d20adv + d4", "2d20kh1 + 2d20kh1 + 1d4"],
    ["-1d4 + 1d20", "−1d4 + 1d20"],
    ["4d6kh3", "4d6kh3"],
    ["4d6k3", "4d6kh3"],
    ["4d6dl1", "4d6kh3"],
    ["4d6dl", "4d6kh3"],
    ["4d6dh1", "4d6kl3"],
    ["2d20kh", "2d20kh1"],
    ["d%", "1d100"],
    ["500d6", "500d6"],
    ["1d1000000 - 1000000", "1d1000000 − 1000000"],
    ["2d6mi3 + 4", "2d6mi3 + 4"],
    ["1d20adv mi10 + 7", "2d20kh1mi10 + 7"],
    ["4d6 dl1 mi2", "4d6kh3mi2"],
    ["2d6twice + 1d8 + 3", "2d6twice + 1d8 + 3"],
    ["2d6 mi3 twice", "2d6mi3twice"],
    ["1d20adv + 5 min 18", "2d20kh1 + 5 min 18"],
    ["1d20min15", "1d20 min 15"],
    ["1d4 - 3 MIN 0", "1d4 − 3 min 0"],
    ["250d6twice", "250d6twice"],
  ]) {
    assert.equal(notation(typed(text)), want, text);
  }
});

test("typed rolls that don't make sense", () => {
  for (const text of [
    "", "hello", "5", "1d20 5", "1d20 1d4", "1d20 + ", "1d20 + + 5", "1d20 ++ 5", "d", "1d", "0d6", "1d1", "1d0", "1d1000001",
    "501d6", "500d6 + 1d4", "251d20adv", "1d6adv", "1d20 - 1d20adv", "4d6kh5", "4d6kh0", "4d6dl4", "4d6d1", "1d20advantage",
    "1d20kh1adv", "1.5d6", "1d20 + 1000001", "99999999999999999999d6", "1d20; alert(1)", "1d6mi7", "1d6mi0", "1d6mi", "2d6kh1twice", "1d20advtwice", "251d6twice", "1d20 min", "min 5", "1d20 min 5 + 2",
    "1d20 min 1000001", "1d20 min -5",
  ]) {
    assert.throws(() => parseRoll(text), Error, text);
  }
});

test("notation can be typed back in", () => {
  for (const text of ["2d20kh1 + 1d4 − 1d6 + 5", "−1d4 + 1d20 − 3", "4d6kl2 + 4d6kh3", "2d20kl1mi10 + 2d6mi3twice − 2 min 8"]) {
    assert.equal(notation(typed(text)), text);
  }
});

test("advantage only changes plain d20s", () => {
  const bless = parseRoll("1d20 + 1d4 - 1d6 + 5");
  const build = (mode) => notation(buildRequest(bless.pool, bless.modifier, mode));
  assert.equal(build("normal"), "1d20 + 1d4 − 1d6 + 5");
  assert.equal(build("advantage"), "2d20kh1 + 1d4 − 1d6 + 5");
  assert.equal(build("disadvantage"), "2d20kl1 + 1d4 − 1d6 + 5");
  assert.equal(notation(typed("2d20 + 1d4", "advantage")), "2d20kh1 + 2d20kh1 + 1d4");
  assert.equal(notation(typed("2d20kl1 + 1d20", "advantage")), "2d20kl1 + 2d20kh1");
  assert.equal(buildRequest([], 5, "advantage"), null);
});

test("a minimum stays when you add advantage", () => {
  assert.equal(notation(typed("1d20mi10 + 5", "advantage")), "2d20kh1mi10 + 5");
});

test("old presets can be added to", () => {
  const old = { dice: [{ count: 4, sides: 6 }], modifier: 1, keepMode: "highest", keepCount: 3 };
  const two = { dice: [{ count: 3, sides: 8 }, { count: 2, sides: 4 }], modifier: 0, keepMode: "highest", keepCount: 2 };
  assert.deepEqual(moveKeepRule(old), typed("4d6kh3 + 1"));
  assert.equal(notation(moveKeepRule(old)), notation(old));
  assert.equal(moveKeepRule(two), two);

  const preset = (more) => ({ id: "a", name: "A", request: old, ...more });
  const load = (...presets) => {
    globalThis.localStorage = { getItem: () => JSON.stringify(presets) };
    return loadPresets();
  };
  assert.deepEqual(load(preset())[0].request, typed("4d6kh3 + 1"));
  assert.deepEqual(load(preset({ request: two }))[0].request, two);
  const good = preset({ request: typed("1d20mi10 + 5 min 18"), damage: typed("2d6mi3twice"), critAt: 19 });
  assert.deepEqual(load(good), [good]);
  const bad = (text, group) => ({ ...typed(text), dice: [{ ...typed(text).dice[0], ...group }] });
  for (const broken of [
    preset({ critAt: 21 }), preset({ critAt: "19" }), preset({ request: { ...old, floor: -1 } }), preset({ request: bad("1d6", { min: 7 }) }),
    preset({ request: bad("2d6kh1", { twice: true }) }), preset({ damage: bad("251d6", { twice: true }) }), null, 5,
  ]) {
    assert.deepEqual(load(broken, good), [good], JSON.stringify(broken));
  }
});

test("bonuses", () => {
  assert.deepEqual(parseBonus("-1d4"), { pool: [{ count: 1, sides: 4, subtract: true }], modifier: 0, floor: undefined });
  assert.deepEqual(parseBonus("1d8 + 2"), { pool: [{ count: 1, sides: 8 }], modifier: 2, floor: undefined });
  assert.deepEqual(parseBonus("−5"), { pool: [], modifier: -5, floor: undefined });
  for (const text of ["", " ", "x", "5 5", "min 3"]) assert.throws(() => parseBonus(text), Error, text);
});

test("rolls the DM asks for", () => {
  const ask = (text, bonus, mode = "normal", reliable = false) => notation(askRequest(typed(text), { bonus, mode, reliable }));
  assert.equal(ask("1d20", ""), "1d20");
  assert.equal(ask("1d20", "+7"), "1d20 + 7");
  assert.equal(ask("1d20", "5 + 1d4", "advantage", true), "2d20kh1mi10 + 1d4 + 5");
  assert.equal(ask("1d20adv", "3", "normal", true), "2d20kh1mi10 + 3");
  assert.equal(ask("1d20", "4 min 18", "disadvantage"), "2d20kl1 + 4 min 18");
  assert.equal(ask("1d20mi12 + 1d6", "", "normal", true), "1d20mi12 + 1d6");
  assert.throws(() => ask("1d20", "lots"));
});

test("damage can't be negative", () => {
  assert.equal(notation(damageRequest(typed("1d4 - 3"))), "1d4 − 3 min 0");
  assert.equal(notation(damageRequest(typed("1d8 - 1d4 + 3"))), "1d8 − 1d4 + 3 min 0");
  assert.equal(notation(damageRequest(typed("1d8 + 3"))), "1d8 + 3");
  assert.equal(notation(damageRequest(typed("1d4 - 3 min 1"))), "1d4 − 3 min 1");
});

test("showing what happened to a die", () => {
  const die = (sides, value, more) => ({ sides, value, dropped: false, ...more });
  assert.deepEqual(dieValues(die(6, 4)), [4]);
  assert.deepEqual(dieValues(die(6, 1, { min: 3 })), [1, 3]);
  assert.deepEqual(dieValues(die(6, 5, { min: 3 })), [5]);
  assert.deepEqual(dieValues(die(20, 2, { past: [1], min: 10 })), [1, 2, 10]);
  assert.deepEqual(dieValues(die(8, 2, { min: 8 })), [8]);

  const request = { ...typed("1d20 + 5"), dice: [...typed("1d20").dice, { count: 1, sides: 6, twice: true, added: true }] };
  const response = { dice: [die(20, 4, { min: 10 }), die(6, 5), die(6, 3, { dropped: true })], modifier: 5, total: 20 };
  assert.deepEqual(response.dice.map((_, i) => isAdded(request, response.dice, i)), [false, true, true]);
  assert.equal(plainTotal(response), 20);
  assert.ok(wasChanged({ request, response }));
  assert.ok(wasChanged({ request: typed("1d20"), response: { dice: [die(20, 4, { past: [1] })] } }));
  assert.ok(!wasChanged({ request: typed("1d20"), response: { dice: [die(20, 4, { past: null })] } }));
});

test("only your newest roll can change", () => {
  const history = [
    { id: 5, rollId: "x" },
    { id: 4, ref: "d", as: "Goblin" },
    { id: 3, ref: "c" },
    { id: 2, ref: "b", for: "Alice" },
    { id: 1, ref: "a" },
  ];
  assert.deepEqual(history.filter((e) => canChange(e, history)).map((e) => e.id), [4, 3, 2]);
});

test("changed rolls replace the old version", () => {
  const history = [{ id: 3 }, { id: 2, rollId: "a", v: 1 }, { id: 1, rollId: "b", v: 1 }];
  assert.deepEqual(mergeHistory(history, [{ id: 4, rollId: "a", v: 2 }], 10), [{ id: 3 }, { id: 2, rollId: "a", v: 2 }, { id: 1, rollId: "b", v: 1 }]);
  assert.deepEqual(mergeHistory(history, [{ id: 5, rollId: "c" }, { id: 4 }], 4).map((e) => e.id), [5, 4, 3, 2]);
});

test("critical damage doubles the dice, not the modifier", () => {
  for (const [damage, want] of [
    ["1d8 + 3", "2d8 + 3"],
    ["2d6 + 1d8 + 4", "4d6 + 2d8 + 4"],
    ["1d8 - 1d4 + 3", "2d8 − 1d4 + 3"],
    ["4d6kh3 + 1", "8d6kh6 + 1"],
    ["4d6kh3 + 1d8", "8d6kh6 + 2d8"],
  ]) {
    const request = typed(damage);
    const before = structuredClone(request);
    assert.equal(notation(critical(request)), want, damage);
    assert.deepEqual(request, before, "the original changed");
  }
});

test("natural 20s are about the d20 that counts", () => {
  const die = (sides, value, more) => ({ sides, value, dropped: false, ...more });
  const natural = (...dice) => naturalD20({ dice });
  assert.equal(natural(die(20, 20)), 20);
  assert.equal(natural(die(20, 20), die(4, 2)), 20);
  assert.equal(natural(die(20, 20, { dropped: true }), die(20, 7)), 7);
  assert.equal(natural(die(20, 20), die(20, 3)), undefined);
  assert.equal(natural(die(20, 5), die(20, 20, { subtract: true })), 5);
  assert.equal(natural(die(6, 6)), undefined);
  assert.equal(natural(die(20, 1, { min: 10 })), 10);
});

test("initiative rolls", () => {
  for (const [bonus, mode, want] of [
    ["", "normal", "1d20"],
    ["3", "normal", "1d20 + 3"],
    ["+3", "normal", "1d20 + 3"],
    ["-1", "normal", "1d20 − 1"],
    [" − 1 ", "normal", "1d20 − 1"],
    ["3 + 1d4", "advantage", "2d20kh1 + 1d4 + 3"],
    ["2", "disadvantage", "2d20kl1 + 2"],
  ]) {
    assert.equal(notation(initiativeRequest(bonus, mode)), want, bonus);
  }
  for (const bonus of ["abc", "1d20", "3 4", "+"]) assert.throws(() => initiativeRequest(bonus, "normal"), Error, bonus);
});

test("names for new combatants", () => {
  assert.deepEqual(combatantNames([], " Goblin ", 1), ["Goblin"]);
  assert.deepEqual(combatantNames([], "Goblin", 3), ["Goblin 1", "Goblin 2", "Goblin 3"]);
  assert.deepEqual(combatantNames(["Goblin 1", "Orc 7", "goblin 3"], "Goblin", 2), ["Goblin 4", "Goblin 5"]);
  assert.deepEqual(combatantNames(["Goblin"], "Goblin", 1), ["Goblin 2"]);
  assert.deepEqual(combatantNames(["Goblin King"], "Goblin", 1), ["Goblin"]);
  const long = combatantNames([], "A".repeat(24), 10);
  assert.ok(long.every((n) => n.length <= 24) && new Set(long).size === 10);
});

test("who's next", () => {
  const c = (id, ready = true) => ({ id, ready });
  const next = (turn, ...order) => nextUp({ turn, order })?.id;
  assert.equal(next("a", c("a"), c("b"), c("x", false)), "b");
  assert.equal(next("b", c("a"), c("b"), c("x", false)), "a");
  assert.equal(next("", c("a"), c("b")), undefined);
  assert.equal(next("a", c("a")), undefined);
  assert.equal(nextUp(null), undefined);
});
