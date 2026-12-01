import { objectNames, type RuntimeTransport } from "@wailsio/runtime";
import { counted, rollsOf } from "./dice";
import { plainTotal } from "./rolls";
import { KeepMode, type DieResult, type EntropyStatus, type RollRequest, type RollResponse } from "./api";
import { IDLE_SESSION } from "./idle";

export const previewTransport: RuntimeTransport = {
  async call(object, _method, _window, args) {
    if (object === objectNames.Clipboard) return navigator.clipboard.writeText(args.text);
    if (object === objectNames.Call) {
      switch (args.methodName) {
        case "arii/internal/roller.HybridRoller.ExecuteRoll":
          return previewRoll(args.args[0]);
        case "arii/internal/roller.HybridRoller.GetEntropyStatus":
          return PREVIEW_STATUS;
        case "arii/internal/session.Manager.State":
          return IDLE_SESSION;
        case "arii/internal/session.Manager.TakeLink":
          return "";
      }
    }
    throw new Error("Not available in the browser preview");
  },
};

const PREVIEW_STATUS: EntropyStatus = {
  online: false,
  drandRound: 0,
  label: "Browser preview (crypto.getRandomValues)",
  ageSeconds: 0,
  source: "",
  lastError: "",
  chainHash: "",
  pollSeconds: 0,
};

function uniform(sides: number): number {
  const limit = Math.floor(0x1_0000_0000 / sides) * sides;
  const buf = new Uint32Array(1);
  for (;;) {
    crypto.getRandomValues(buf);
    if (buf[0] < limit) return (buf[0] % sides) + 1;
  }
}

function previewRoll(req: RollRequest): RollResponse {
  const dice: DieResult[] = [];
  const keep = (from: DieResult[], mode: KeepMode, count: number) => {
    const best = [...from].sort((a, b) => (mode === KeepMode.KeepHighest ? counted(b) - counted(a) : counted(a) - counted(b)));
    for (const d of best.slice(count)) d.dropped = true;
  };
  for (const g of req.dice ?? []) {
    const group = Array.from(
      { length: rollsOf(g) },
      (): DieResult => ({ sides: g.sides, value: uniform(g.sides), dropped: false, subtract: g.subtract, min: g.min }),
    );
    if (g.twice) {
      const sets = [group.slice(0, g.count), group.slice(g.count)];
      const [first, second] = sets.map((set) => set.reduce((sum, d) => sum + counted(d), 0));
      for (const d of sets[second > first ? 0 : 1]) d.dropped = true;
    } else if (g.keep) keep(group, g.keep, g.keepCount ?? 1);
    dice.push(...group);
  }
  if (req.keepMode !== KeepMode.KeepAll) keep(dice, req.keepMode, req.keepCount);
  const response = { total: 0, dice, modifier: req.modifier, drandRound: 0, entropyStatus: "Browser preview" };
  return { ...response, total: Math.max(plainTotal(response), req.floor ?? -Infinity) };
}
