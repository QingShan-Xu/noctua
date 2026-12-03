import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { MotionConfig } from "motion/react";
import { PersistQueryClientProvider } from "@tanstack/react-query-persist-client";
import "./index.css";
import App from "./App";
import { DESKTOP_EASE } from "./lib/motion";
import {
  NOCTUA_CACHE_BUSTER,
  NOCTUA_PERSIST_MAX_AGE,
  noctuaPersister,
  queryClient,
  shouldDehydrateNoctuaQuery,
} from "./lib/queryClient";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <MotionConfig reducedMotion="user" transition={{ duration: 0.28, ease: DESKTOP_EASE }}>
      <PersistQueryClientProvider
        client={queryClient}
        persistOptions={{
          persister: noctuaPersister,
          maxAge: NOCTUA_PERSIST_MAX_AGE,
          buster: NOCTUA_CACHE_BUSTER,
          dehydrateOptions: {
            shouldDehydrateQuery: shouldDehydrateNoctuaQuery,
          },
        }}
      >
        <App />
      </PersistQueryClientProvider>
    </MotionConfig>
  </StrictMode>,
);
