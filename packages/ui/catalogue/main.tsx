import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { Catalogue } from "./Catalogue";
import { screens } from "./screens";
import "./catalogue.css";

const asked = new URLSearchParams(location.search);
const screen = Object.entries(screens).find(([name]) => name === asked.get("screen"))?.[1];
if (screen) for (const name of ["theme", "app"]) document.documentElement.setAttribute(`data-${name}`, asked.get(name) ?? "");

const root = document.getElementById("root");
if (root) createRoot(root).render(<StrictMode>{screen ?? <Catalogue />}</StrictMode>);
