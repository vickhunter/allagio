export const SUPPORTED_CURRENCIES = ["USD", "EUR", "GBP"];

export function toMinor(amount: string): number {
  return Math.round(Number(amount) * 100);
}

export function formatMoney(amount: number, currency: string): string {
  return new Intl.NumberFormat("en", { style: "currency", currency }).format(amount);
}
