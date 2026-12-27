import { mount } from "svelte";
import "@fontsource-variable/jetbrains-mono";
import App from "./App.svelte";

const target = document.getElementById("app");
if (!target) throw new Error("Missing #app element");

export default mount(App, { target });
