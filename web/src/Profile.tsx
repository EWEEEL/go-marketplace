import { useState, useRef, type FormEvent, type ChangeEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import {
  CalendarDays,
  ChevronLeft,
  MapPin,
  Pencil,
  Send,
  LogOut,
  Camera,
  Trash2,
} from "lucide-react";
import {
  api,
  ApiError,
  useLoad,
  message,
  signOut,
  type User,
  type Category,
  type Seller,
  type Photo,
} from "./api";
import { validateName } from "./Auth";
import { Avatar } from "./Avatar";
import { Catalog, Problem } from "./Catalog";

const since = new Intl.DateTimeFormat("ru-RU", {
  month: "long",
  year: "numeric",
  day: "numeric",
});
function count(n: number) {
  const last = n % 10;
  const word =
    n % 100 >= 11 && n % 100 <= 14
      ? "объявлений"
      : last === 1
        ? "объявление"
        : last >= 2 && last <= 4
          ? "объявления"
          : "объявлений";
  return n + " " + word;
}

export function Profile({
  user,
  categories,
  onLogout,
}: {
  user?: User;
  categories: Category[];
  onLogout: () => void;
}) {
  const { id } = useParams();
  const { data: seller, error, retry } = useLoad<Seller>("/sellers/" + id);
  const [failure, setFailure] = useState("");
  const [busy, wait] = useState(false);
  async function logout() {
    wait(true);
    try {
      await signOut();
      onLogout();
    } catch (e) {
      setFailure(message(e));
      wait(false);
    }
  }
  if (error) return <Problem error={error} retry={retry} />;
  if (!seller) return <p role="status">Загрузка профиля…</p>;
  const own = user?.id === seller.id;
  return (
    <>
      <Link className="back" to="/">
        <ChevronLeft size={18} />
        Каталог
      </Link>
      <section className="profile" aria-label="Профиль продавца">
        <Avatar name={seller.username} url={seller.avatar_url} />
        <div className="profile-info">
          <h1>{seller.username}</h1>
          <div className="facts">
            {seller.city && (
              <span>
                <MapPin size={16} />
                {seller.city}
              </span>
            )}
            <span>
              <CalendarDays size={16} />
              На LABS с {since.format(new Date(seller.created_at))}
            </span>
            <Link to={"/sellers/" + id}>{count(seller.product_count)}</Link>
          </div>
          {seller.bio && <p className="description">{seller.bio}</p>}
          {seller.telegram && (
            <a
              className="contact textlink"
              target="_blank"
              rel="noopener noreferrer"
              href={"https://t.me/" + seller.telegram}
            >
              <Send size={17} />@{seller.telegram}
            </a>
          )}
        </div>
        {own && (
          <div className="profile-actions">
            <Link className="primary" to="/profile/edit">
              <Pencil size={16} />
              Редактировать профиль
            </Link>
            <Link className="secondary" to="/mine">
              Мои объявления
            </Link>
            <button type="button" disabled={busy} onClick={logout}>
              <LogOut size={17} />
              Выйти
            </button>
            {failure && <p role="alert">{failure}</p>}
          </div>
        )}
      </section>
      <Catalog sellerId={seller.id} user={user} categories={categories} />
    </>
  );
}

const fields = [
  {
    name: "username",
    label: "Имя продавца",
    auto: "nickname",
    placeholder: "Имя или название магазина",
  },
  {
    name: "city",
    label: "Город",
    auto: "address-level2",
    placeholder: "Например, Владивосток",
  },
  {
    name: "bio",
    label: "О себе",
    auto: "off",
    placeholder: "Что вы продаёте и как передаёте покупки?",
  },
  {
    name: "telegram",
    label: "Telegram",
    auto: "off",
    placeholder: "@username",
  },
] as const;

export function EditProfile({
  user,
  onChange,
}: {
  user: User;
  onChange: (u: User) => void;
}) {
  const back = "/sellers/" + user.id;
  const go = useNavigate();
  const [busy, wait] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [status, setStatus] = useState("");
  const picker = useRef<HTMLInputElement>(null);
  async function avatar(file?: File) {
    if (busy) return;
    if (
      file &&
      (!["image/jpeg", "image/png"].includes(file.type) ||
        file.size > 5 * 1024 * 1024)
    ) {
      setErrors({ avatar: "Выберите фото в формате JPEG или PNG до 5 МБ." });
      setStatus("");
      return;
    }
    const body = new FormData();
    if (file) body.set("file", file);
    setErrors({});
    wait(true);
    setStatus("Обновление…");
    try {
      const photo = await api<Photo | undefined>(
        "/me/avatar",
        file ? "POST" : "DELETE",
        file ? body : undefined,
      );
      onChange({ ...user, avatar_url: photo?.url || "" });
      setStatus(file ? "Фото профиля обновлено" : "Фото удалено");
    } catch (e) {
      setErrors({ avatar: message(e) });
      setStatus("");
    } finally {
      wait(false);
    }
  }
  function pick(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (file) void avatar(file);
    e.target.value = "";
  }
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (busy) return;
    const form = e.currentTarget;
    const data = Object.fromEntries(new FormData(form));
    function fail(key: string, text: string) {
      setErrors({ [key]: text });
      (form.elements.namedItem(key) as HTMLElement)?.focus();
    }
    const invalid = validateName(String(data.username));
    if (invalid) return fail("username", invalid);
    wait(true);
    setErrors({});
    try {
      const profile = await api<User>("/me", "PUT", data);
      onChange(profile);
      go(back, { replace: true });
    } catch (e) {
      if (e instanceof ApiError && e.field) fail(e.field, e.message);
      else setErrors({ form: message(e) });
    } finally {
      wait(false);
    }
  }
  return (
    <section className="narrow edit-profile">
      <Link className="back" to={back}>
        <ChevronLeft size={18} />
        Мой профиль
      </Link>
      <h1 id="profile-title">Редактирование профиля</h1>
      <div className="edit-photo">
        <Avatar name={user.username} url={user.avatar_url} />
        <div>
          <div className="actions">
            <input
              hidden
              ref={picker}
              type="file"
              aria-label="Фото профиля"
              accept="image/jpeg,image/png"
              onChange={pick}
            />
            <button
              className="secondary"
              type="button"
              disabled={busy}
              onClick={() => picker.current?.click()}
            >
              <Camera size={18} />
              {user.avatar_url ? "Заменить фото" : "Загрузить фото"}
            </button>
            {user.avatar_url && (
              <button
                type="button"
                className="danger"
                disabled={busy}
                onClick={() => void avatar()}
              >
                <Trash2 size={16} />
                Удалить фото
              </button>
            )}
          </div>
          <small role="status">
            {status || "JPEG или PNG до 5 МБ. Фото изменится сразу."}
          </small>
          {errors.avatar && <small role="alert">{errors.avatar}</small>}
        </div>
      </div>
      <form
        className="stack"
        aria-labelledby="profile-title"
        onSubmit={save}
        noValidate
      >
        {fields.map(({ name, label, placeholder, auto }) => {
          const props = {
            name,
            id: name,
            autoComplete: auto,
            defaultValue:
              name === "telegram" && user.telegram
                ? "@" + user.telegram
                : user[name],
            placeholder,
            required: name === "username",
            readOnly: busy,
            "aria-describedby": name + "-hint",
            "aria-invalid": !!errors[name],
            onChange: () => {
              if (errors[name]) setErrors({});
            },
          };
          return (
            <div key={name}>
              <label htmlFor={name}>{label}</label>
              {name === "bio" ? (
                <textarea {...props} rows={4} />
              ) : (
                <input {...props} />
              )}
              <small
                id={name + "-hint"}
                className={errors[name] ? "invalid" : ""}
                aria-live="polite"
              >
                {errors[name] ||
                  (name === "telegram"
                    ? "Ссылку увидят все. Оставьте поле пустым, чтобы скрыть контакт."
                    : name === "bio"
                      ? "До 500 символов"
                      : name === "username"
                        ? "Обязательное поле, от 2 до 40 символов"
                        : "")}
              </small>
            </div>
          );
        })}
        <p className="private-email">
          Почта для входа · {user.email}
          <small>Видна только вам</small>
        </p>
        {errors.form && <p role="alert">{errors.form}</p>}
        <div className="actions">
          <button type="submit" className="primary" disabled={busy}>
            Сохранить изменения
          </button>
          <Link className="textlink" to={back}>
            Отмена
          </Link>
        </div>
      </form>
    </section>
  );
}
