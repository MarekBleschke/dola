import { spawnSync } from "node:child_process";
import { createServer } from "vite";

const firstPort = 8660;
const lastPort = 8664;
const phone = process.argv.includes("--phone");

function tailscale(...args) {
  const { status, stdout, stderr, error } = spawnSync("tailscale", args, { encoding: "utf8" });
  if (status !== 0) {
    throw new Error(error?.message ?? stderr.trim());
  }
  return stdout;
}

async function listen(server, reserved) {
  for (let port = firstPort; port <= lastPort; port++) {
    if (reserved[port]) continue;
    try {
      await server.listen(port);
      return port;
    } catch (error) {
      if (error.code !== "EADDRINUSE" && error.message !== `Port ${port} is already in use`) {
        throw error;
      }
    }
  }
  throw new Error(`No catalogue port is available between ${firstPort} and ${lastPort}.`);
}

let server;
try {
  let name;
  let reserved = {};
  if (phone) {
    const status = JSON.parse(tailscale("status", "--json"));
    name = status.Self?.DNSName?.replace(/\.$/, "");
    if (!name) {
      throw new Error("Tailscale is not running. Start it, or use mise run catalogue.");
    }
    reserved = JSON.parse(tailscale("serve", "status", "--json") || "{}").TCP ?? {};
  }

  server = await createServer();
  const port = await listen(server, reserved);
  if (phone) {
    const current = JSON.parse(tailscale("serve", "status", "--json") || "{}");
    if (current.TCP?.[port]) {
      throw new Error(`Tailscale already serves port ${port}. Try starting the catalogue again.`);
    }
    tailscale("serve", "--bg", `--https=${port}`, `http://127.0.0.1:${port}`);
    process.on("exit", () => {
      try {
        tailscale("serve", `--https=${port}`, "off");
      } catch (error) {
        console.error(error.message);
      }
    });
    for (const signal of ["SIGINT", "SIGTERM", "SIGHUP"]) process.on(signal, () => process.exit());
    console.log(`Catalogue ready: https://${name}:${port} (Ctrl-C stops it and releases the port)`);
  } else {
    server.printUrls();
  }
} catch (error) {
  await server?.close();
  console.error(error.message);
  process.exitCode = 1;
}
