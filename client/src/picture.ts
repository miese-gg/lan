import { HubError } from "./api/hub";

const RATIO = 16 / 9;
const MAX_WIDTH = 1280;

/** The largest 16:9 part from the middle of a picture, and the size to draw it in. Small pictures stay small. */
export function crop(width: number, height: number) {
  const cutWidth = Math.min(width, height * RATIO);
  const cutHeight = cutWidth / RATIO;
  const targetWidth = Math.max(1, Math.round(Math.min(MAX_WIDTH, cutWidth)));
  return {
    left: (width - cutWidth) / 2,
    top: (height - cutHeight) / 2,
    cutWidth,
    cutHeight,
    width: targetWidth,
    height: Math.max(1, Math.round(targetWidth / RATIO)),
  };
}

function read(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(new Error("The file can't be read"));
    reader.readAsDataURL(file);
  });
}

/**
 * Turns any picture the system can open into a small 16:9 JPEG, as a data URL. Drawing it anew also
 * leaves out everything else in the file, such as the place where a photo was taken.
 */
export async function preparePicture(file: Blob): Promise<string> {
  try {
    const image = new Image();
    image.src = await read(file);
    await image.decode();
    const { left, top, cutWidth, cutHeight, width, height } = crop(image.naturalWidth, image.naturalHeight);
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext("2d")!;
    // JPEG has no transparency, so the app's background shows through instead.
    context.fillStyle = "#0a0f1a";
    context.fillRect(0, 0, width, height);
    context.imageSmoothingQuality = "high";
    context.drawImage(image, left, top, cutWidth, cutHeight, 0, 0, width, height);
    const result = canvas.toDataURL("image/jpeg", 0.85);
    if (result.startsWith("data:image/jpeg")) return result;
  } catch {
    // Explained below.
  }
  throw new HubError("picture_unreadable");
}
