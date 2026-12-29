import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { I18nProvider } from "@/lib/i18n";
import { ThemeProvider } from "@/lib/theme";
import { TooltipProvider } from "@/components/ui/tooltip";
import { Gate } from "./Account";
import App from "./App";
import "./index.css";

// Carry over drafts and preferences from before the LakeRelay rename.
for (const key of ["theme", "appearance:v2", "prototype:v6"]) {
  try {
    const oldKey = "agent-data-studio:" + key;
    const newKey = "lakerelay:" + key;
    const saved = localStorage.getItem(oldKey);
    if (saved !== null && localStorage.getItem(newKey) === null) {
      localStorage.setItem(newKey, saved);
      localStorage.removeItem(oldKey);
    }
  } catch {
    // Storage may be blocked or full. Leave the original value intact.
  }
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider>
      <I18nProvider>
        <TooltipProvider>
          <Gate><App /></Gate>
        </TooltipProvider>
      </I18nProvider>
    </ThemeProvider>
  </StrictMode>
);
