import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { createPicoteraProvider } from "./provider.ts";

export default function (pi: ExtensionAPI) {
  pi.registerProvider(createPicoteraProvider());
}
