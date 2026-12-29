import { Check, Globe } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useI18n, type Locale } from "@/lib/i18n";

const OPTIONS: Array<{ value: Locale; label: string; short: string }> = [
  { value: "en", label: "English", short: "EN" },
  { value: "zh-CN", label: "简体中文", short: "中文" },
];

export function LanguageSwitcher({ showLabel = true }: { showLabel?: boolean }) {
  const { locale, setLocale } = useI18n();
  const current = OPTIONS.find((o) => o.value === locale) ?? OPTIONS[0];

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size={showLabel ? "sm" : "icon"}
          className={showLabel ? "h-7 gap-1 px-2 text-[12px] font-medium" : "h-7 w-7"}
          title={locale === "en" ? "Switch language" : "切换语言"}
          aria-label={locale === "en" ? "Switch language" : "切换语言"}
          data-no-i18n
        >
          <Globe className="h-3.5 w-3.5" />
          {showLabel && <span className="tabular-nums">{current.short}</span>}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-[132px]" data-no-i18n>
        {OPTIONS.map((opt) => (
          <DropdownMenuItem
            key={opt.value}
            onClick={() => setLocale(opt.value)}
            className="flex items-center justify-between gap-2 text-[13px]"
          >
            <span>{opt.label}</span>
            {opt.value === locale && <Check className="h-3.5 w-3.5 text-primary" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
