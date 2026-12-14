import { useEffect, useRef, useState, type FormEvent } from "react";
import { SlidersHorizontal, X } from "lucide-react";
import { money } from "./api";

type Bounds = { min_price: string; max_price: string };
const presets: Bounds[] = [
  { min_price: "", max_price: "3000" },
  { min_price: "3000", max_price: "5000" },
  { min_price: "5000", max_price: "10000" },
  { min_price: "10000", max_price: "" },
];

function normalize(value: string) {
  return value.replace(/\s/g, "").replace(",", ".");
}

function caption({ min_price: min, max_price: max }: Bounds) {
  if (min && max)
    return (
      Number(min).toLocaleString("ru-RU") + " – " + money.format(Number(max))
    );
  if (min) return "От " + money.format(Number(min));
  if (max) return "До " + money.format(Number(max));
  return "Цена";
}

function issue(bounds: Bounds) {
  const { min_price: min, max_price: max } = bounds;
  for (const price of [min, max]) {
    if (price && !/^\d{1,9}(?:\.\d{1,2})?$/.test(price))
      return "Введите сумму от 0 до 999 999 999,99 ₽ с точностью до копейки.";
  }
  if (min && max && Number(min) > Number(max))
    return "Цена «от» не может быть выше цены «до».";
  return "";
}

export function PriceFilter({
  applied,
  apply,
}: {
  applied: Bounds;
  apply: (v: Bounds) => void;
}) {
  const wrap = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const first = useRef<HTMLInputElement>(null);
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(applied);
  const [checked, check] = useState(false);
  const clean = {
    min_price: normalize(draft.min_price),
    max_price: normalize(draft.max_price),
  };
  const error = checked ? issue(clean) : "";
  const active = !!(applied.min_price || applied.max_price);

  useEffect(() => {
    setOpen(false);
  }, [applied.min_price, applied.max_price]);

  useEffect(() => {
    if (!open) return;
    function outside(e: Event) {
      if (!wrap.current?.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("pointerdown", outside);
    document.addEventListener("focusin", outside);
    if (!matchMedia("(pointer: coarse)").matches)
      first.current?.focus({ preventScroll: true });
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("focusin", outside);
    };
  }, [open]);

  useEffect(() => {
    if (!open) return;
    // A seller's bio can push the price controls below the fold on mobile.
    const frame = requestAnimationFrame(() => {
      const element = panel.current;
      if (!element) return;
      const bottom =
        element.getBoundingClientRect().top + element.offsetHeight + 20;
      if (bottom > window.innerHeight) {
        window.scrollBy({
          top: bottom - window.innerHeight,
          behavior: matchMedia("(prefers-reduced-motion: reduce)").matches
            ? "instant"
            : "smooth",
        });
      }
    });
    return () => cancelAnimationFrame(frame);
  }, [open, error]);

  function close() {
    setOpen(false);
    trigger.current?.focus({ preventScroll: true });
  }
  function reset() {
    setDraft({ min_price: "", max_price: "" });
    check(false);
    close();
    if (active) apply({ min_price: "", max_price: "" });
  }
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    check(true);
    if (issue(clean)) return;
    close();
    if (
      clean.min_price !== applied.min_price ||
      clean.max_price !== applied.max_price
    )
      apply(clean);
  }

  return (
    <div
      ref={wrap}
      className="price-control"
      onKeyDown={(e) => {
        if (open && e.key === "Escape") {
          e.preventDefault();
          close();
        }
      }}
    >
      <div className={active ? "price-toggle applied" : "price-toggle"}>
        <button
          type="button"
          className="secondary"
          ref={trigger}
          aria-expanded={open}
          aria-haspopup="dialog"
          aria-controls="price-panel"
          onClick={() => {
            setDraft(applied);
            check(false);
            setOpen(!open);
          }}
        >
          <SlidersHorizontal aria-hidden size={17} />
          <span>{caption(applied)}</span>
        </button>
        {active && (
          <button
            type="button"
            className="remove-price"
            aria-label="Сбросить цену"
            onClick={reset}
          >
            <X size={16} />
          </button>
        )}
      </div>
      <div
        role="dialog"
        aria-labelledby="price-title"
        ref={panel}
        hidden={!open}
        inert={!open}
        className="price-panel"
        id="price-panel"
      >
        <div className="price-title">
          <h2 id="price-title">Цена</h2>
          <button
            type="button"
            aria-label="Закрыть фильтр цены"
            onClick={close}
          >
            <X size={20} />
          </button>
        </div>
        <form onSubmit={submit} method="get" aria-label="Диапазон цен">
          <div className="price-inputs">
            {(["min_price", "max_price"] as const).map((field, index) => (
              <div key={field}>
                <label htmlFor={index ? "max" : "min"}>
                  {index ? "До" : "От"}
                </label>
                <div className="amount">
                  <input
                    ref={index ? undefined : first}
                    id={index ? "max" : "min"}
                    type="text"
                    name={field}
                    inputMode="decimal"
                    autoComplete="off"
                    maxLength={18}
                    placeholder={index ? "Любая" : "0"}
                    value={draft[field]}
                    aria-invalid={!!error}
                    aria-describedby={error ? "price-error" : undefined}
                    onChange={(e) =>
                      setDraft({ ...draft, [field]: e.currentTarget.value })
                    }
                  />
                  <span aria-hidden>₽</span>
                </div>
              </div>
            ))}
          </div>
          {error && (
            <p role="alert" id="price-error">
              {error}
            </p>
          )}
          <div className="presets">
            {presets.map((range) => (
              <button
                type="button"
                key={caption(range)}
                aria-pressed={
                  clean.min_price === range.min_price &&
                  clean.max_price === range.max_price
                }
                onClick={() => {
                  setDraft(range);
                  check(false);
                }}
              >
                {caption(range)}
              </button>
            ))}
          </div>
          <div className="price-actions">
            <button type="button" className="reset-price" onClick={reset}>
              Сбросить
            </button>
            <button type="submit" className="primary">
              Применить
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
