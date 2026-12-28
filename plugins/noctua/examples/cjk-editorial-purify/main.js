function run(input) {
  if (input.kind !== "paragraph") return input.text;
  return input.text
    .replace(/\r\n?/g, "\n")
    .replace(/[ \t]+$/gm, "")
    .replace(/([\u3400-\u9fff])\n(?=[\u3400-\u9fff])/g, "$1")
    .replace(/\n{3,}/g, "\n\n");
}
