import {
  useEffect,
  useLayoutEffect,
  useState,
  useRef,
  type FormEvent,
} from "react";
import { createRoot } from "react-dom/client";
import {
  HashRouter,
  Link,
  Routes,
  Route,
  useLocation,
  useNavigate,
  Navigate,
} from "react-router-dom";
import { Sun, Moon, Heart, UserRound, Plus, Search } from "lucide-react";
import {
  restore,
  signedIn,
  message,
  useLoad,
  type User,
  type Category,
} from "./api";
import { Catalog, Problem } from "./Catalog";
import { Profile, EditProfile } from "./Profile";
import { Avatar } from "./Avatar";
import { Auth } from "./Auth";
import { Listing } from "./Listing";
import "@fontsource-variable/manrope";

function ThemeButton() {
  const [dark, setDark] = useState(
    document.documentElement.dataset.theme === "dark",
  );
  const label = dark ? "Светлая тема" : "Тёмная тема";
  function toggle() {
    const theme = dark ? "light" : "dark";
    document.documentElement.dataset.theme = theme;
    localStorage.setItem("labs-theme", theme);
    setDark(!dark);
  }
  return (
    <button
      className="icon theme-button"
      type="button"
      onClick={toggle}
      title={label}
      aria-label={label}
    >
      {dark ? <Sun size={21} /> : <Moon size={21} />}
    </button>
  );
}

function Header({ user }: { user?: User }) {
  const { pathname, search } = useLocation();
  const navigate = useNavigate();
  const params = new URLSearchParams(search);
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const term = String(new FormData(e.currentTarget).get("q")).trim();
    params.delete("page");
    if (!term && params.get("sort") === "relevance") params.delete("sort");
    if (term) params.set("q", term);
    else params.delete("q");
    navigate(
      (["/mine", "/favorites"].includes(pathname) ||
      pathname.startsWith("/sellers/")
        ? pathname
        : "/") +
        "?" +
        params,
    );
  }
  return (
    <header>
      <div className="container bar">
        <Link className="brand" to="/">
          <img src="/mark.svg" alt="" width="44" height="44" />
          <span>
            LABS<small>Маркетплейс</small>
          </span>
        </Link>
        <search>
          <form method="get" action="#/" className="search" onSubmit={submit}>
            <label className="visually-hidden" htmlFor="search">
              Поиск по названию
            </label>
            <input
              key={params.get("q") || ""}
              name="q"
              id="search"
              type="search"
              maxLength={120}
              autoCapitalize="none"
              spellCheck={false}
              defaultValue={params.get("q") || ""}
              placeholder={
                pathname.startsWith("/sellers/")
                  ? "Поиск у продавца"
                  : "Поиск по объявлениям"
              }
            />
            <button aria-label="Найти" type="submit">
              <Search size={22} />
            </button>
          </form>
        </search>
        <nav aria-label="Личный кабинет">
          <ThemeButton />
          <Link
            className="icon"
            aria-label="Избранное"
            title="Избранное"
            to="/favorites"
          >
            <Heart
              size={23}
              fill={pathname === "/favorites" ? "currentColor" : "none"}
            />
          </Link>
          <Link
            className="account"
            title={user?.username}
            to={user ? "/sellers/" + user.id : "/login"}
            aria-label={user ? "Мой профиль" : "Войти"}
          >
            {user ? (
              <Avatar name={user.username} url={user.avatar_url} />
            ) : (
              <>
                <UserRound size={22} />
                <span>Войти</span>
              </>
            )}
          </Link>
          <Link className="primary" to="/new">
            <Plus size={19} />{" "}
            <span>
              Разместить<span className="long"> объявление</span>
            </span>
          </Link>
        </nav>
      </div>
    </header>
  );
}

function App() {
  const navigate = useNavigate();
  const loc = useLocation();
  const main = useRef<HTMLElement>(null);
  const page = new URLSearchParams(loc.search).get("page");
  const [user, setUser] = useState<User>();
  const [checking, check] = useState(signedIn);
  const [error, setError] = useState("");
  const categories = useLoad<Category[]>("/categories");
  useEffect(() => {
    function expired() {
      setUser(undefined);
      navigate("/login", { replace: true });
    }
    window.addEventListener("sessionexpired", expired);
    restore()
      .then(setUser)
      .catch((e) => setError(message(e)))
      .finally(() => check(false));
    return () => window.removeEventListener("sessionexpired", expired);
  }, []);
  useLayoutEffect(() => {
    window.scrollTo(0, 0);
    main.current?.focus({ preventScroll: true });
  }, [loc.pathname, page]);
  if (error) return <Problem error={error} retry={() => location.reload()} />;
  if (checking)
    return (
      <p className="container" role="status">
        Загрузка…
      </p>
    );
  const login = (
    <Navigate replace to="/login" state={{ from: loc.pathname + loc.search }} />
  );
  return (
    <>
      <Header user={user} />
      <main
        className="container scene"
        ref={main}
        tabIndex={-1}
        key={(user?.id || 0) + loc.pathname}
      >
        {categories.error ? (
          <Problem error={categories.error} retry={categories.retry} />
        ) : !categories.data ? (
          <p role="status">Загрузка каталога…</p>
        ) : (
          <Routes>
            {["/", "/mine", "/favorites"].map((path) => (
              <Route
                key={path}
                path={path}
                element={
                  path !== "/" && !user ? (
                    login
                  ) : (
                    <Catalog
                      key={path}
                      categories={categories.data!}
                      user={user}
                    />
                  )
                }
              />
            ))}
            <Route
              path="/sellers/:id"
              element={
                <Profile
                  categories={categories.data}
                  user={user}
                  onLogout={() => {
                    setUser(undefined);
                    navigate("/", { replace: true });
                  }}
                />
              }
            />
            <Route
              path="/profile/edit"
              element={
                user ? <EditProfile user={user} onChange={setUser} /> : login
              }
            />
            <Route
              path="/login"
              element={
                user ? (
                  <Navigate replace to={loc.state?.from || "/"} />
                ) : (
                  <Auth key="login" register={false} onLogin={setUser} />
                )
              }
            />
            <Route
              path="/register"
              element={
                user ? (
                  <Navigate replace to={loc.state?.from || "/"} />
                ) : (
                  <Auth key="register" register onLogin={setUser} />
                )
              }
            />
            <Route
              path="/new"
              element={
                !user ? (
                  login
                ) : (
                  <Listing edit categories={categories.data} user={user} />
                )
              }
            />
            <Route
              path="/products/:id"
              element={<Listing categories={categories.data} user={user} />}
            />
            <Route
              path="/products/:id/edit"
              element={
                !user ? (
                  login
                ) : (
                  <Listing edit categories={categories.data} user={user} />
                )
              }
            />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        )}
      </main>
    </>
  );
}

createRoot(document.getElementById("root")!).render(
  <HashRouter>
    <App />
  </HashRouter>,
);
