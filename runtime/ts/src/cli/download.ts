import {
  chmodSync,
  createWriteStream,
  mkdirSync,
  renameSync,
  rmSync,
} from "node:fs";
import { dirname } from "node:path";
import { pipeline } from "node:stream/promises";

// Downloads a binary to the cache path. Download to a temp file and rename
// on success: a partial file left at the cache destination would be trusted
// by existsSync on the next run.
export async function downloadBinary(
  url: string,
  destination: string,
  platform: NodeJS.Platform = process.platform,
): Promise<void> {
  mkdirSync(dirname(destination), { recursive: true });
  const response = await fetch(url);
  if (!response.ok) {
    throw new Error(`Failed to download ${url}: HTTP ${response.status}`);
  }
  if (!response.body) {
    throw new Error(`Failed to download ${url}: empty response body`);
  }
  const tempPath = `${destination}.tmp-${process.pid}`;
  try {
    await pipeline(response.body, createWriteStream(tempPath));
  } catch (error) {
    rmSync(tempPath, { force: true });
    throw error;
  }
  if (platform !== "win32") {
    chmodSync(tempPath, 0o755);
  }
  renameSync(tempPath, destination);
}
