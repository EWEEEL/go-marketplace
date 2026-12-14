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
