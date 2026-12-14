import { useState, type FormEvent } from "react";
import {
  Link,
  useLocation,
  useNavigate,
  useSearchParams,
} from "react-router-dom";
import {
  LayoutGrid,
  Monitor,
  Armchair,
  Shirt,
  Dumbbell,
  Palette,
  Car,
  Ellipsis,
  Heart,
  SlidersHorizontal,
  ImageOff,
  ArrowDownUp,
  ChevronLeft,
  ChevronRight,
} from "lucide-react";
import {
  api,
  message,
  useLoad,
  money,
  date,
  type Product,
  type Category,
  type User,
  type Page,
} from "./api";

export function Problem({
  error,
  retry,
}: {
  error: string;
  retry: () => void;
}) {
  return (
    <div className="notice">
      <p role="alert">{error}</p>
      <button className="secondary" type="button" onClick={retry}>
        Повторить
      </button>
    </div>
  );
}

export function Favorite({
  item,
  user,
  removed,
}: {
  item: Product;
  user?: User;
  removed?: () => void;
}) {
  const navigate = useNavigate();
  const loc = useLocation();
  const [saved, save] = useState(item.favorite);
  const [busy, wait] = useState(false);
  const [error, setError] = useState("");
  async function toggle() {
    if (!user)
      return navigate("/login", { state: { from: loc.pathname + loc.search } });
    wait(true);
    setError("");
    try {
      await api("/products/" + item.id + "/favorite", saved ? "DELETE" : "PUT");
      save(!saved);
      if (saved) removed?.();
    } catch (e) {
      setError(message(e));
    } finally {
      wait(false);
    }
  }
  return (
    <div className="save">
      <button
        className="icon"
        disabled={busy}
        type="button"
        aria-label={saved ? "Убрать из избранного" : "В избранное"}
        aria-pressed={saved}
        onClick={toggle}
      >
        <Heart size={21} fill={saved ? "currentColor" : "none"} />
      </button>
      {error && <p role="alert">{error}</p>}
    </div>
  );
}

const icons = [
  LayoutGrid,
  Monitor,
  Armchair,
  Shirt,
  Dumbbell,
  Palette,
  Car,
  Ellipsis,
];
const sorts = [
  ["newest", "Сначала новые"],
  ["oldest", "Сначала старые"],
  ["price_asc", "Сначала дешевле"],
  ["price_desc", "Сначала дороже"],
];

export function Catalog({
  user,
  categories,
}: {
  user?: User;
  categories: Category[];
}) {
  const [params, change] = useSearchParams();
  const { pathname } = useLocation();
  const favorites = pathname === "/favorites";
  const mine = pathname === "/mine";
  const endpoint = favorites
    ? "/me/favorites"
    : mine
      ? "/me/products"
      : "/products";
  const query = params.get("q");
  const heading = mine
    ? "Мои объявления"
    : favorites
      ? "Избранное"
      : query
        ? "Поиск «" + query + "»"
        : "Все объявления";
  const [open, expand] = useState(false);
  const { data, error, retry } = useLoad<Page>(endpoint + "?" + params);
  const activePrice = params.has("min_price") || params.has("max_price");
  function update(changes: Record<string, string>) {
    const next = new URLSearchParams(params);
    next.delete("page");
    for (const [key, value] of Object.entries(changes)) {
      if (value) next.set(key, value);
      else next.delete(key);
    }
    change(next);
  }
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    update({
      min_price: String(form.get("min_price")),
      max_price: String(form.get("max_price")),
    });
    expand(false);
  }
  return (
    <>
      <nav className="categories" aria-label="Категории">
        {[{ id: 0, name: "Все категории" }, ...categories].map((c) => {
          const Icon = icons[c.id] || Ellipsis;
          return (
            <button
              key={c.id}
              type="button"
              aria-pressed={Number(params.get("category_id")) === c.id}
              onClick={() => update({ category_id: c.id ? String(c.id) : "" })}
            >
              <Icon aria-hidden size={19} />
              {c.name}
            </button>
          );
        })}
      </nav>
      <div className="toolbar">
        <h1>{heading}</h1>
        <div className="controls">
          {params.size > 0 && (
            <button
              type="button"
              className="textlink"
              onClick={() => {
                change({});
                expand(false);
              }}
            >
              Сбросить
            </button>
          )}
          <button
            type="button"
            className="secondary"
            aria-expanded={open}
            aria-controls="filters"
            onClick={() => expand(!open)}
          >
            <SlidersHorizontal size={17} />{" "}
            {activePrice ? "Цена задана" : "Цена"}
          </button>
          <details
            className="sorting"
            onBlur={(e) => {
              if (!e.currentTarget.contains(e.relatedTarget))
                e.currentTarget.open = false;
            }}
            onKeyDown={(e) => {
              if (e.key === "Escape") e.currentTarget.open = false;
            }}
          >
            <summary className="secondary">
              <ArrowDownUp size={17} />
              {sorts.find((s) => s[0] === params.get("sort"))?.[1] ||
                sorts[0][1]}
            </summary>
            <div>
              {sorts.map(([k, v]) => (
                <button
                  type="button"
                  key={k}
                  aria-pressed={(params.get("sort") || "newest") === k}
                  onClick={(e) => {
                    e.currentTarget.closest("details")!.open = false;
                    update({ sort: k === "newest" ? "" : k });
                  }}
                >
                  {v}
                </button>
              ))}
            </div>
          </details>
        </div>
      </div>
      {mine && <p className="owner">{user?.email}</p>}
      <search hidden={!open} id="filters">
        <form
          key={params.toString()}
          method="get"
          action={"#" + pathname}
          onSubmit={submit}
          className="filters"
          aria-label="Фильтры"
        >
          <div>
            <label htmlFor="min">Цена от, ₽</label>
            <input
              id="min"
              name="min_price"
              defaultValue={params.get("min_price") || ""}
              type="number"
              step="0.01"
              min="0"
              max="999999999.99"
              inputMode="decimal"
            />
          </div>
          <div>
            <label htmlFor="max">Цена до, ₽</label>
            <input
              id="max"
              name="max_price"
              defaultValue={params.get("max_price") || ""}
              type="number"
              step="0.01"
              min="0"
              max="999999999.99"
              inputMode="decimal"
            />
          </div>
          <button className="primary" type="submit">
            Применить
          </button>
        </form>
      </search>
      {error ? (
        <Problem error={error} retry={retry} />
      ) : !data ? (
        <div className="grid" role="status" aria-label="Загрузка объявлений">
          {Array.from({ length: 6 }, (_, i) => (
            <div key={i} className="placeholder" />
          ))}
        </div>
      ) : (
        <>
          {!data.items.length ? (
            <div className="notice">
              <h2>
                {params.size
                  ? "Ничего не найдено"
                  : favorites
                    ? "В избранном пока пусто"
                    : mine
                      ? "У вас пока нет объявлений"
                      : "Объявлений пока нет"}
              </h2>
              {params.size ? (
                <button
                  className="secondary"
                  type="button"
                  onClick={() => change({})}
                >
                  Сбросить фильтры
                </button>
              ) : favorites ? (
                <Link className="textlink" to="/">
                  Открыть каталог
                </Link>
              ) : (
                <Link className="textlink" to="/new">
                  Разместить объявление
                </Link>
              )}
            </div>
          ) : (
            <div className="grid">
              {data.items.map((p, i) => (
                <article key={p.id}>
                  <Link className="tile" to={"/products/" + p.id}>
                    {p.images.length ? (
                      <img
                        src={p.images[0].url}
                        loading={i > 3 ? "lazy" : "eager"}
                        alt=""
                        width="480"
                        height="360"
                      />
                    ) : (
                      <div className="placeholder">
                        <ImageOff />
                        Без фото
                      </div>
                    )}
                    <div className="caption">
                      <h2>{p.title}</h2>
                      <strong>{money.format(p.price)}</strong>
                    </div>
                    <div className="meta">
                      <span>{p.category.name}</span>
                      <time dateTime={p.created_at}>
                        {date.format(new Date(p.created_at))}
                      </time>
                    </div>
                  </Link>
                  <Favorite
                    item={p}
                    user={user}
                    removed={favorites ? retry : undefined}
                  />
                </article>
              ))}
            </div>
          )}
          {(data.page > 1 || data.has_more) && (
            <nav className="pager" aria-label="Страницы">
              <button
                disabled={data.page <= 1}
                className="secondary"
                type="button"
                onClick={() => update({ page: String(data.page - 1) })}
              >
                <ChevronLeft size={17} /> Назад
              </button>
              <span>Страница {data.page}</span>
              <button
                disabled={!data.has_more}
                className="secondary"
                type="button"
                onClick={() => update({ page: String(data.page + 1) })}
              >
                Далее <ChevronRight size={17} />
              </button>
            </nav>
          )}
        </>
      )}
    </>
  );
}
