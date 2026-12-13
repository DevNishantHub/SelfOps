/** Up to two capital letters for a person with no picture. */
export function initialsOf(user) {
  const source = (user?.name || user?.email || "?").trim();
  const words = source.includes("@") ? [source.split("@")[0]] : source.split(/\s+/);
  const letters =
    words.length > 1 ? words[0][0] + words[words.length - 1][0] : words[0].slice(0, 2);
  return letters.toUpperCase();
}

export const AVATAR_SIZE = 256;
export const MAX_PICK_BYTES = 8 * 1024 * 1024;

/**
 * Crops a picked image to a centred square and shrinks it to a small JPEG, so
 * uploads stay tiny whatever the photo's size. Resolves to a Blob.
 */
export async function squareJpeg(file, size = AVATAR_SIZE) {
  if (!/^image\/(png|jpe?g|webp|gif)$/.test(file.type)) {
    throw Error("Choose a PNG, JPEG, WebP or GIF picture.");
  }
  if (file.size > MAX_PICK_BYTES) throw Error("That picture is too large (8 MB at most).");
  let bitmap;
  try {
    bitmap = await createImageBitmap(file);
  } catch {
    throw Error("That file could not be read as a picture.");
  }
  const side = Math.min(bitmap.width, bitmap.height);
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = Math.min(size, side);
  const ctx = canvas.getContext("2d");
  ctx.fillStyle = "#fff"; // JPEG has no transparency
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.drawImage(
    bitmap,
    (bitmap.width - side) / 2,
    (bitmap.height - side) / 2,
    side,
    side,
    0,
    0,
    canvas.width,
    canvas.height,
  );
  bitmap.close?.();
  const blob = await new Promise((resolve) => canvas.toBlob(resolve, "image/jpeg", 0.85));
  if (!blob) throw Error("Could not prepare that picture.");
  return blob;
}
