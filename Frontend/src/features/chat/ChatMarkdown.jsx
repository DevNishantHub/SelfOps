import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import "./markdown.css";

const components = {
  table: ({ children }) => (
    <div className="overflow-x-auto">
      <table>{children}</table>
    </div>
  ),
};

export default function ChatMarkdown({ text }) {
  return (
    <div className="chat-markdown min-w-0 max-w-full rounded-2xl rounded-bl-md border border-neutral-700 bg-neutral-900 px-4 py-2.5 leading-relaxed sm:max-w-[85%]">
      <Markdown
        remarkPlugins={[remarkGfm]}
        components={components}
        skipHtml
        disallowedElements={["img"]}
      >
        {text}
      </Markdown>
    </div>
  );
}
