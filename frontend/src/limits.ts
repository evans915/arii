// TestUILimitsMatch reads these, so keep the format.
export const MAX_DICE_PER_ROLL = 500;
export const MAX_SIDES = 1_000_000;
export const MAX_MODIFIER = 1_000_000;
export const MAX_NAME_LENGTH = 24;
export const MAX_LABEL_LENGTH = 40;

export const clampModifier = (n: number): number => Math.min(MAX_MODIFIER, Math.max(-MAX_MODIFIER, Math.trunc(n) || 0));
