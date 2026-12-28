export type View = "findings" | "preview" | "cover" | "meta";

export type PaletteCommand = { id: string; title: string; icon: string; hint?: string; enabled: boolean };

// Event payloads are not part of the generated bindings, so the EPUBCheck
// report shape is declared here (mirrors epubcheck.Report in Go).
export type CheckIssue = { severity: string; id: string; message: string; path: string; line: number; column: number };
export type CheckReport = {
  version: string;
  file: string;
  fatal: number;
  error: number;
  warning: number;
  usage: number;
  issues: CheckIssue[];
};
// Payload of the "epubcheck:fixed" event (mirrors main.FixEPUBResult).
export type FixReport = { outPath: string; after: CheckReport | null; warnings: string[] };
