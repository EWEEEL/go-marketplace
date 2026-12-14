import { useState, type FormEvent } from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router-dom";
import { ChevronLeft, ImageOff, Trash2, Pencil, X } from "lucide-react";
import {
  api,
  message,
  useLoad,
  money,
  date,
  type Product,
  type Category,
  type User,
  type Photo,
} from "./api";
import { Avatar } from "./Avatar";
import { Favorite, Problem } from "./Catalog";

type Props = { user?: User; categories: Category[]; edit?: boolean };

export function Listing(props: Props) {
  const { id } = useParams();
  const { state } = useLocation();
  const back = state?.back || "/";
  const label = back.startsWith("/sellers/")
    ? "Профиль продавца"
    : back.startsWith("/mine")
      ? "Мои объявления"
      : back.startsWith("/favorites")
        ? "Избранное"
        : "Каталог";
  return (
    <>
      <Link className="back" to={back}>
        <ChevronLeft size={18} />
        {label}
      </Link>
      {id ? (
        <Existing key={id + (props.edit ? "/edit" : "")} {...props} id={id} />
      ) : (
        <Editor categories={props.categories} />
      )}
    </>
  );
}

function Existing({ id, user, categories, edit }: Props & { id: string }) {
  const { state } = useLocation();
  const preview =
    !edit && state?.preview?.id === Number(id) ? state.preview : undefined;
  const { data, error, retry } = useLoad<Product>("/products/" + id, preview);
  if (error) return <Problem error={error} retry={retry} />;
  if (!data)
    return (
      <div className="placeholder loading" role="status">
        Загрузка…
      </div>
    );
  if (edit)
    return user?.id === data.seller ? (
      <Editor item={data} categories={categories} />
    ) : (
      <p role="alert">Изменять товар может только продавец.</p>
    );
  return <Detail item={data} user={user} />;
}

function Detail({ item, user }: { item: Product; user?: User }) {
  const [current, select] = useState(0);
  const selected = item.images[current] || item.images[0];
  const [error, setError] = useState("");
  const navigate = useNavigate();
  async function remove() {
    if (!window.confirm("Удалить объявление и все фотографии?")) return;
    try {
      await api("/products/" + item.id, "DELETE");
      navigate("/mine", { replace: true });
    } catch (e) {
      setError(message(e));
    }
  }
  return (
    <section className="detail">
      <div>
        {selected ? (
          <img
            className="hero"
            key={selected.id}
            src={selected.url}
            alt={item.title}
          />
        ) : (
          <div className="placeholder">
            <ImageOff />
            Без фото
          </div>
        )}
        {item.images.length > 1 && (
          <div className="thumbs">
            {item.images.map((img, i) => (
              <button
                type="button"
                key={img.id}
                aria-pressed={img.id === selected.id}
                onClick={() => select(i)}
              >
                <img alt={"Фото " + (i + 1)} src={img.url} />
              </button>
            ))}
          </div>
        )}
      </div>
      <div className="stack">
        <div className="caption">
          <h1>{item.title}</h1>
          <Favorite key={String(item.favorite)} item={item} user={user} />
        </div>
        <strong className="price">{money.format(item.price)}</strong>
        <p className="description">{item.description}</p>
        <dl>
          <dt>Категория</dt>
          <dd>{item.category.name}</dd>
          <dt>Дата публикации</dt>
          <dd>{date.format(new Date(item.created_at))}</dd>
        </dl>
        <Link className="seller-link" to={"/sellers/" + item.seller}>
          <Avatar name={item.seller_name} url={item.seller_avatar} />
          <div>
            <small>Продавец</small>
            <strong>{item.seller_name}</strong>
          </div>
          <ChevronLeft size={20} aria-hidden />
        </Link>
        {user?.id === item.seller && (
          <div className="actions">
            <Link className="primary" to={"/products/" + item.id + "/edit"}>
              <Pencil size={16} />
              Редактировать
            </Link>
            <button type="button" className="danger" onClick={remove}>
              <Trash2 size={17} />
              Удалить
            </button>
          </div>
        )}
        {error && <p role="alert">{error}</p>}
      </div>
    </section>
  );
}

function Editor({
  item,
  categories,
}: {
  item?: Product;
  categories: Category[];
}) {
  const navigate = useNavigate();
  const { state } = useLocation();
  const [images, setImages] = useState(item?.images || []);
  const [error, setError] = useState<string>(state?.error || "");
  const [busy, wait] = useState(false);
  const [progress, setProgress] = useState("");
  const endpoint = item ? "/products/" + item.id : "/products";
  async function remove(img: Photo) {
    if (!window.confirm("Удалить фотографию сразу?")) return;
    wait(true);
    try {
      await api(endpoint + "/images/" + img.id, "DELETE");
      setImages(images.filter((v) => v.id !== img.id));
    } catch (e) {
      setError(message(e));
    } finally {
      wait(false);
    }
  }
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    const files = (form.getAll("photos") as File[]).filter((f) => f.name);
    if (files.length + images.length > 8)
      return setError("Можно добавить не более восьми фото.");
    if (
      files.some(
        (f) =>
          !["image/png", "image/jpeg"].includes(f.type) ||
          f.size > 5 * 1024 * 1024,
      )
    )
      return setError("Выберите JPEG или PNG до 5 МиБ каждый.");
    setError("");
    wait(true);
    setProgress("Сохранение…");
    let saved: Product | undefined;
    const attached: Photo[] = [];
    try {
      saved = await api<Product>(endpoint, item ? "PUT" : "POST", {
        title: form.get("title"),
        description: form.get("description"),
        category_id: Number(form.get("category_id")),
        price: Number(form.get("price")),
      });
      for (const file of files) {
        setProgress(
          "Загрузка фото " + (attached.length + 1) + " из " + files.length,
        );
        const fd = new FormData();
        fd.append("file", file);
        attached.push(
          await api<Photo>("/products/" + saved.id + "/images", "POST", fd),
        );
      }
      navigate("/products/" + saved.id, { replace: true });
    } catch (e) {
      if (!saved) return setError(message(e));
      const text =
        "Объявление сохранено. Загружено фото " +
        attached.length +
        " из " +
        files.length +
        ". " +
        message(e);
      if (!item)
        navigate("/products/" + saved.id + "/edit", {
          replace: true,
          state: { error: text },
        });
      else {
        setError(text);
        setImages([...images, ...attached]);
        const fileInput = document.querySelector<HTMLInputElement>("#photos");
        if (fileInput) fileInput.value = "";
      }
    } finally {
      wait(false);
    }
  }
  return (
    <section className="narrow">
      <h1 id="editor">
        {item ? "Редактирование объявления" : "Новое объявление"}
      </h1>
      <form
        method="post"
        action={"/api" + endpoint}
        onSubmit={submit}
        className="stack"
        aria-labelledby="editor"
      >
        <div>
          <label htmlFor="title">Название</label>
          <input
            id="title"
            name="title"
            defaultValue={item?.title}
            maxLength={120}
            required
          />
        </div>
        <div className="pair">
          <div>
            <label htmlFor="category">Категория</label>
            <select
              id="category"
              name="category_id"
              defaultValue={item?.category.id || ""}
              required
            >
              <option value="" disabled>
                Выберите категорию
              </option>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label htmlFor="price">Цена, ₽</label>
            <input
              id="price"
              type="number"
              inputMode="decimal"
              name="price"
              defaultValue={item?.price}
              min="0.01"
              max="999999999.99"
              step="0.01"
              required
            />
          </div>
        </div>
        <div>
          <label htmlFor="description">Описание</label>
          <textarea
            rows={5}
            id="description"
            name="description"
            defaultValue={item?.description}
            maxLength={4000}
            required
          />
        </div>
        <div>
          <label htmlFor="photos">Фотографии (необязательно)</label>
          {images.length > 0 && (
            <div className="thumbs">
              {images.map((img, i) => (
                <button
                  disabled={busy}
                  key={img.id}
                  type="button"
                  onClick={() => remove(img)}
                  aria-label={"Удалить фото " + (i + 1)}
                >
                  <img src={img.url} alt="" />
                  <X size={20} />
                </button>
              ))}
            </div>
          )}
          <input
            id="photos"
            name="photos"
            type="file"
            accept="image/png,image/jpeg"
            multiple
            aria-describedby="photo-limit"
          />
          <small id="photo-limit">
            До 8 файлов .jpg или .png, каждый до 5 МиБ и 16 Мп.
          </small>
        </div>
        {error && <p role="alert">{error}</p>}
        <div className="actions">
          <button type="submit" className="primary" disabled={busy}>
            {busy ? progress : item ? "Сохранить изменения" : "Опубликовать"}
          </button>
          <Link to={item ? endpoint : "/"}>Отмена</Link>
        </div>
      </form>
    </section>
  );
}
