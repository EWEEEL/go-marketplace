import { useEffect, useState, type FormEvent } from "react";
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
import {
  LibraryBig,
  Heart,
  UserRound,
  Plus,
  LogOut,
  Search,
  Eye,
  EyeOff,
} from "lucide-react";
import {
  api,
  message,
  useLoad,
  type User,
  type Session,
  type Category,
} from "./api";
import { Catalog, Problem } from "./Catalog";
import { Listing } from "./Listing";
import "@fontsource-variable/manrope";

function Header({ user, logout }: { user?: User; logout: () => void }) {
  const { pathname, search } = useLocation();
  const navigate = useNavigate();
  const params = new URLSearchParams(search);
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const term = String(new FormData(e.currentTarget).get("q")).trim();
    params.delete("page");
    if (term) params.set("q", term);
    else params.delete("q");
    navigate(
      (["/mine", "/favorites"].includes(pathname) ? pathname : "/") +
        "?" +
        params,
    );
  }
  return (
    <header>
      <div className="container bar">
        <Link className="brand" to="/">
          <LibraryBig aria-hidden size={34} strokeWidth={2.6} />
          Полка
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
              placeholder="Поиск по объявлениям"
            />
            <button aria-label="Найти" type="submit">
              <Search size={22} />
            </button>
          </form>
        </search>
        <nav aria-label="Личный кабинет">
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
            title={user?.email}
            to={user ? "/mine" : "/login"}
            aria-label={user ? "Мои объявления" : "Войти"}
          >
            <UserRound size={22} />
            <span>{user ? "Мои объявления" : "Войти"}</span>
          </Link>
          <Link className="primary" to="/new">
            <Plus size={19} />{" "}
            <span>
              Разместить<span className="long"> объявление</span>
            </span>
          </Link>
          {user && (
            <button
              type="button"
              className="icon"
              title="Выйти"
              aria-label="Выйти"
              onClick={logout}
            >
              <LogOut size={20} />
            </button>
          )}
        </nav>
      </div>
    </header>
  );
}

function Auth({
  register,
  onLogin,
}: {
  register: boolean;
  onLogin: (user: User) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [visible, show] = useState(false);
  const { state } = useLocation();
  const path = register ? "/auth/register" : "/auth/login";
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      const data = await api<Session>(
        path,
        "POST",
        Object.fromEntries(new FormData(e.currentTarget)),
      );
      sessionStorage.setItem("access", data.access_token);
      onLogin(data.user);
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="narrow auth">
      <h1 id="auth">{register ? "Регистрация" : "Вход в Полку"}</h1>
      <form
        className="stack"
        action={"/api" + path}
        method="post"
        aria-labelledby="auth"
        onSubmit={submit}
      >
        <div>
          <label htmlFor="email">Электронная почта</label>
          <input
            name="email"
            type="email"
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            autoCorrect="off"
            id="email"
            maxLength={254}
            required
          />
        </div>
        <div>
          <label htmlFor="password">Пароль</label>
          <div className="password">
            <input
              name="password"
              id="password"
              type={visible ? "text" : "password"}
              required
              minLength={register ? 8 : undefined}
              autoComplete={register ? "new-password" : "current-password"}
              aria-describedby={register ? "hint" : undefined}
            />
            <button
              className="icon"
              type="button"
              aria-pressed={visible}
              aria-label="Показать пароль"
              onClick={() => show(!visible)}
            >
              {visible ? <EyeOff size={19} /> : <Eye size={19} />}
            </button>
          </div>
          {register && (
            <small id="hint">Минимум 8 символов, максимум 72 байта.</small>
          )}
        </div>
        {error && <p role="alert">{error}</p>}
        <button type="submit" className="primary" disabled={busy}>
          {busy ? "Подождите…" : register ? "Создать аккаунт" : "Войти"}
        </button>
      </form>
      <Link
        className="textlink"
        state={state}
        to={register ? "/login" : "/register"}
      >
        {register ? "Уже есть аккаунт? Войти" : "Зарегистрироваться"}
      </Link>
    </section>
  );
}

function App() {
  const navigate = useNavigate();
  const loc = useLocation();
  const [user, setUser] = useState<User>();
  const [checking, check] = useState(!!sessionStorage.getItem("access"));
  const categories = useLoad<Category[]>("/categories");
  function logout() {
    sessionStorage.removeItem("access");
    setUser(undefined);
    navigate("/");
  }
  useEffect(() => {
    function expired() {
      setUser(undefined);
      navigate("/login", { replace: true });
    }
    window.addEventListener("sessionexpired", expired);
    if (sessionStorage.getItem("access"))
      api<User>("/me")
        .then(setUser)
        .catch(() => sessionStorage.removeItem("access"))
        .finally(() => check(false));
    return () => window.removeEventListener("sessionexpired", expired);
  }, []);
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [loc.pathname, loc.search]);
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
      <Header user={user} logout={logout} />
      <main className="container" key={user?.id || 0}>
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
