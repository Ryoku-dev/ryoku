import { Harness } from "./dev/harness.tsx";
import { Shell } from "./shell/shell.tsx";

// #/harness/... renders one piece for shots; everything else is the app
export const App = () => location.hash.startsWith("#/harness/") ? <Harness route={location.hash} /> : <Shell />;
