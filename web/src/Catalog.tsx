import { PriceFilter } from "./PriceFilter";
import { useState } from "react";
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
const defaultSorts = [
  ["newest", "Сначала новые"],
  ["oldest", "Сначала старые"],
  ["price_asc", "Сначала дешевле"],
  ["price_desc", "Сначала дороже"],
];

export function Catalog({
  user,
  categories,
  sellerId,
}: {
  sellerId?: number;
  user?: User;
  categories: Category[];
}) {
  const [params, change] = useSearchParams();
  const { pathname, search } = useLocation();
  const favorites = pathname === "/favorites";
  const mine = pathname === "/mine";
  const endpoint = sellerId
    ? `/sellers/${sellerId}/products`
    : favorites
      ? "/me/favorites"
      : mine
        ? "/me/products"
        : "/products";
  const query = params.get("q");
  const sorts = query
    ? [["relevance", "По релевантности"], ...defaultSorts]
    : defaultSorts;
  const heading = sellerId
    ? query
      ? "Поиск «" + query + "»"
      : "Объявления продавца"
    : mine
      ? "Мои объявления"
      : favorites
        ? "Избранное"
        : query
          ? "Поиск «" + query + "»"
          : "Все объявления";
  const { data, error, retry, pending, loadedPath } = useLoad<Page>(
    endpoint + "?" + params,
  );
  const applied = {
    min_price: params.get("min_price") || "",
    max_price: params.get("max_price") || "",
  };
  const showReset = [...params.keys()].some(
    (key) => key !== "min_price" && key !== "max_price",
  );
  function update(changes: Record<string, string>) {
    const next = new URLSearchParams(params);
    next.delete("page");
    for (const [key, value] of Object.entries(changes)) {
      if (value) next.set(key, value);
      else next.delete(key);
    }
    change(next);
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
        {sellerId ? (
          <h2 className="seller-title">{heading}</h2>
        ) : (
          <h1>{heading}</h1>
        )}
        <div className="controls">
          {showReset && (
            <button
              type="button"
              className="textlink"
              onClick={() => change({})}
            >
              Сбросить
            </button>
          )}
          <PriceFilter applied={applied} apply={update} />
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
                  aria-pressed={(params.get("sort") || sorts[0][0]) === k}
                  onClick={(e) => {
                    e.currentTarget.closest("details")!.open = false;
                    update({ sort: k === sorts[0][0] ? "" : k });
                  }}
                >
                  {v}
                </button>
              ))}
            </div>
          </details>
        </div>
      </div>
      {mine && (
        <Link className="owner textlink" to={"/sellers/" + user?.id}>
          Открыть профиль
        </Link>
      )}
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
              ) : favorites || (sellerId && sellerId !== user?.id) ? (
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
            <div className="grid results" aria-busy={pending} key={loadedPath}>
              {data.items.map((p, i) => (
                <article key={p.id}>
                  <Link
                    className="tile"
                    to={"/products/" + p.id}
                    state={{ back: pathname + search, preview: p }}
                  >
                    {p.images.length ? (
                      <div className="tile-photo">
                        <img
                          src={p.images[0].url}
                          loading={i > 3 ? "lazy" : "eager"}
                          alt=""
                          width="480"
                          height="360"
                        />
                      </div>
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
