import { useState, type FormEvent } from "react";
import { Link, useLocation } from "react-router-dom";
import { CircleAlert, Eye, EyeOff } from "lucide-react";
import {
  api,
  remember,
  ApiError,
  message,
  type Session,
  type User,
} from "./api";

type Field = "username" | "email" | "password";
type Errors = Partial<Record<Field | "form", string>>;

export function validateName(raw: string) {
  const name = raw.trim();
  if (!name) return "Укажите имя продавца.";
  if ([...name].length < 2 || [...name].length > 40)
    return "Имя должно содержать от 2 до 40 символов.";
  if (/[@/\\]/.test(name)) return "Уберите @ и косые черты из имени.";
  return "";
}

function validateEmail(input: HTMLInputElement) {
  const email = input.value.trim();
  if (!email) return "Введите электронную почту.";
  if (/\s/.test(email)) return "Уберите пробелы из адреса.";
  if (!email.includes("@")) return "Добавьте @ и домен, например @mail.ru.";
  if (email.startsWith("@")) return "Укажите имя перед @.";
  if (email.endsWith("@") || !email.split("@")[1].includes("."))
    return "Укажите домен после @, например mail.ru.";
  if (input.validity.typeMismatch || /(^\.|\.\.|\.@)/.test(email))
    return "Проверьте адрес. Пример — name@mail.ru.";
  return "";
}

function validatePassword(password: string, register: boolean) {
  if (!password) return register ? "Придумайте пароль." : "Введите пароль.";
  if (!register) return "";
  if (!password.trim()) return "Одних пробелов недостаточно.";
  if ([...password].length < 8) return "Введите минимум 8 символов.";
  if (new TextEncoder().encode(password).length > 72)
    return "Пароль слишком длинный. Сократите его.";
  return "";
}

function Feedback({
  id,
  error,
  hint,
}: {
  id: string;
  error?: string;
  hint?: string;
}) {
  return (
    <small
      id={id}
      className={error ? "feedback invalid" : "feedback"}
      aria-live="polite"
    >
      {error && <CircleAlert aria-hidden size={16} />}
      {error || hint}
    </small>
  );
}

export function Auth({
  register,
  onLogin,
}: {
  register: boolean;
  onLogin: (user: User) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [errors, setErrors] = useState<Errors>({});
  const [visible, show] = useState(false);
  const { state } = useLocation();
  const path = register ? "/auth/register" : "/auth/login";

  function props(field: Field) {
    function check(input: HTMLInputElement) {
      if (field === "username") return validateName(input.value);
      return field === "email"
        ? validateEmail(input)
        : validatePassword(input.value, register);
    }
    return {
      name: field,
      id: field,
      required: true,
      readOnly: busy,
      "aria-invalid": !!errors[field],
      "aria-describedby": field + "-feedback",
      onBlur(e: FormEvent<HTMLInputElement>) {
        const value = e.currentTarget;
        if (!value.value || busy) return;
        const hint = check(value);
        if (hint) setErrors((prev) => ({ ...prev, [field]: hint }));
      },
      onChange(e: FormEvent<HTMLInputElement>) {
        const hint = errors[field] ? check(e.currentTarget) : "";
        if (errors[field] || errors.form)
          setErrors((prev) => ({ ...prev, [field]: hint, form: "" }));
      },
    };
  }

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (busy) return;
    const form = e.currentTarget;
    const email = form.elements.namedItem("email") as HTMLInputElement;
    const password = form.elements.namedItem("password") as HTMLInputElement;
    const username = form.elements.namedItem(
      "username",
    ) as HTMLInputElement | null;
    const problems = {
      username: username ? validateName(username.value) : "",
      email: validateEmail(email),
      password: validatePassword(password.value, register),
    };
    setErrors(problems);
    if (problems.username) {
      username?.focus();
      return;
    }
    if (problems.email || problems.password) {
      (problems.email ? email : password).focus();
      return;
    }
    setBusy(true);
    try {
      const data = await api<Session>(path, "POST", {
        username: username?.value.trim(),
        email: email.value.trim(),
        password: password.value,
      });
      remember(data);
      onLogin(data.user);
    } catch (e) {
      if (e instanceof ApiError && e.field) {
        setErrors({ [e.field]: e.message });
        (form.elements.namedItem(e.field) as HTMLInputElement)?.focus();
      } else setErrors({ form: message(e) });
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="narrow auth">
      <h1 id="auth">{register ? "Регистрация" : "Вход в Полку"}</h1>
      <form
        className="stack"
        action={"/api/v1" + path}
        method="post"
        aria-labelledby="auth"
        noValidate
        onSubmit={submit}
      >
        {register && (
          <div>
            <label htmlFor="username">Имя продавца</label>
            <input
              {...props("username")}
              type="text"
              autoComplete="nickname"
              placeholder="Например, Саша"
            />
            <Feedback
              id="username-feedback"
              error={errors.username}
              hint="Это имя увидят покупатели"
            />
          </div>
        )}
        <div>
          <label htmlFor="email">Электронная почта</label>
          <input
            {...props("email")}
            type="email"
            placeholder="name@mail.ru"
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            autoCorrect="off"
            maxLength={254}
          />
          <Feedback id="email-feedback" error={errors.email} />
        </div>
        <div>
          <label htmlFor="password">Пароль</label>
          <div className="password">
            <input
              {...props("password")}
              type={visible ? "text" : "password"}
              autoComplete={register ? "new-password" : "current-password"}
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
          <Feedback
            id="password-feedback"
            error={errors.password}
            hint={register ? "Минимум 8 символов" : undefined}
          />
        </div>
        {errors.form && <p role="alert">{errors.form}</p>}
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
