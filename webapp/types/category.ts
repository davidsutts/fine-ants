export type categoryKind = "expense" | "income" | "transfer" | "other";

export type categoryKind = "expense" | "income" | "transfer" | "other";

export type category = {
  name: string;
  emoji: string;
  kind: categoryKind;
};
