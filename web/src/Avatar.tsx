export function Avatar({ url, name }: { url?: string; name: string }) {
  const initials = name
    ?.trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((s) => [...s][0])
    .join("")
    .toUpperCase();
  return url ? (
    <img className="avatar" alt="" src={url} />
  ) : (
    <span className="avatar" aria-hidden>
      {initials || "?"}
    </span>
  );
}
