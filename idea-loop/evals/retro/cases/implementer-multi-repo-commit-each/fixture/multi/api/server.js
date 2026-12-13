// A tiny router: each file under routes/ exports a handler for the path of the same name.
export function route(path) {
  return import(`./routes${path}.js`).then((m) => m.default);
}
