import { memo, useEffect, useId, useLayoutEffect, useRef, useState, type ComponentProps, type ImgHTMLAttributes, type MouseEvent as ReactMouseEvent } from 'react';
import { ListTree, PanelRightClose } from 'lucide-react';
import ReactMarkdown, { type Components, type ExtraProps } from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { useI18n } from '../i18n';
import { markdownUrlTransform, parseAttachmentId } from '../imageAttachments';
import { indexMarkdownHeadings } from '../markdownHeadings';
import { remarkFlowchartFences } from '../mermaid';
import * as App from '../../wailsjs/go/main/App';
import { BrowserOpenURL } from '../../wailsjs/runtime/runtime';
import { MermaidDiagram } from './MermaidDiagram';

function AttachmentImage({ src, alt, title }: ImgHTMLAttributes<HTMLImageElement>) {
  const attachmentId = parseAttachmentId(src);
  const [resolvedSrc, setResolvedSrc] = useState<string | null>(attachmentId ? null : src ?? null);

  useEffect(() => {
    let cancelled = false;
    if (!attachmentId) {
      setResolvedSrc(src ?? null);
      return () => {
        cancelled = true;
      };
    }

    setResolvedSrc(null);
    App.GetAttachmentDataURL(attachmentId)
      .then((dataURL) => {
        if (!cancelled) {
          setResolvedSrc(dataURL);
        }
      })
      .catch((error) => {
        console.error('Failed to load attachment image:', error);
        if (!cancelled) {
          setResolvedSrc(null);
        }
      });

    return () => {
      cancelled = true;
    };
  }, [attachmentId, src]);

  if (!resolvedSrc) {
    return (
      <span className="inline-flex min-h-[5rem] min-w-[8rem] items-center justify-center rounded-lg border border-dashed border-gray-200 bg-gray-50 px-3 py-2 text-sm text-gray-400">
        image
      </span>
    );
  }

  return (
    <img
      src={resolvedSrc}
      alt={alt ?? ''}
      title={title}
      className="my-3 max-h-[520px] max-w-full rounded-lg border border-gray-100 object-contain"
    />
  );
}

function PreviewCodeBlock({ node, children, ...props }: ComponentProps<'pre'> & ExtraProps) {
  const codeNode = node?.children.find((child) => child.type === 'element' && child.tagName === 'code');
  if (codeNode?.type === 'element') {
    const classes = codeNode.properties.className;
    if (Array.isArray(classes) && classes.some((name) => name === 'language-mermaid' || name === 'language-flowchart')) {
      const code = codeNode.children.map((child) => child.type === 'text' ? child.value : '').join('').replace(/\n$/, '');
      return <MermaidDiagram code={code} />;
    }
  }
  return <pre {...props}>{children}</pre>;
}

const markdownComponents: Components = {
  a: ({ href, children, ...props }) => (
    <a
      {...props}
      href={href}
      onClick={(event) => {
        if (href?.startsWith('#')) return;
        event.preventDefault();
        if (href && /^(https?:|mailto:)/i.test(href)) BrowserOpenURL(href);
      }}
    >
      {children}
    </a>
  ),
  img: AttachmentImage,
  pre: PreviewCodeBlock,
};

const MarkdownBody = memo(function MarkdownBody({ markdown }: { markdown: string }) {
  return (
    <ReactMarkdown remarkPlugins={[remarkGfm, remarkFlowchartFences]} components={markdownComponents} urlTransform={markdownUrlTransform}>
      {markdown}
    </ReactMarkdown>
  );
});

export function PreviewMarkdown({ markdown: source, fontSize, compact = false }: { markdown: string; fontSize: string; compact?: boolean }) {
  const [delayed, setDelayed] = useState(source);
  const deferPreview = compact && source.length >= 100_000;
  useEffect(() => {
    if (!deferPreview) {
      setDelayed(source);
      return;
    }
    const timer = window.setTimeout(() => setDelayed(source), 350);
    return () => window.clearTimeout(timer);
  }, [source, deferPreview]);
  const markdown = deferPreview ? delayed : source;
  const { t } = useI18n();
  const headingPrefix = useId();
  const [tocOpen, setTocOpen] = useState(!compact);
  const [tocMaxHeight, setTocMaxHeight] = useState(0);
  const [activeHeadingId, setActiveHeadingId] = useState('');
  const previewRef = useRef<HTMLDivElement | null>(null);
  const articleRef = useRef<HTMLElement | null>(null);
  const [toc, setToc] = useState<Array<{ id: string; text: string; level: number; element: HTMLElement }>>([]);
  useLayoutEffect(() => {
    const headings = articleRef.current?.querySelectorAll<HTMLElement>('h1, h2, h3, h4, h5, h6');
    setToc(indexMarkdownHeadings(headings ?? [], headingPrefix));
  }, [markdown, headingPrefix]);
  useLayoutEffect(() => {
    const scrollContainer = previewRef.current?.parentElement;
    if (!scrollContainer) return;

    const updateTocHeight = () => {
      const style = window.getComputedStyle(scrollContainer);
      const verticalPadding = parseFloat(style.paddingTop) + parseFloat(style.paddingBottom);
      setTocMaxHeight(Math.max(0, scrollContainer.clientHeight - verticalPadding - 16));
    };
    updateTocHeight();
    const observer = new ResizeObserver(updateTocHeight);
    observer.observe(scrollContainer);
    return () => observer.disconnect();
  }, []);
  // 滚动时高亮当前所在章节，目录才有"位置感"
  useEffect(() => {
    const scrollContainer = previewRef.current?.parentElement;
    if (!scrollContainer || toc.length === 0) return;

    let frame = 0;
    const updateActiveHeading = () => {
      frame = 0;
      const containerTop = scrollContainer.getBoundingClientRect().top;
      let nextId = toc[0]?.id ?? '';
      for (const item of toc) {
        if (item.element.getBoundingClientRect().top - containerTop > 24) break;
        nextId = item.id;
      }
      setActiveHeadingId((current) => (current === nextId ? current : nextId));
    };
    const scheduleUpdate = () => {
      if (frame) return;
      frame = requestAnimationFrame(updateActiveHeading);
    };

    updateActiveHeading();
    scrollContainer.addEventListener('scroll', scheduleUpdate, { passive: true });
    return () => {
      scrollContainer.removeEventListener('scroll', scheduleUpdate);
      if (frame) cancelAnimationFrame(frame);
    };
  }, [toc]);
  const jumpToHeading = (event: ReactMouseEvent<HTMLAnchorElement>, id: string) => {
    event.preventDefault();
    const headingElement = toc.find((item) => item.id === id)?.element;
    let scrollContainer = previewRef.current?.parentElement ?? null;
    while (scrollContainer && scrollContainer !== document.body) {
      const overflowY = window.getComputedStyle(scrollContainer).overflowY;
      if (overflowY === 'auto' || overflowY === 'scroll') break;
      scrollContainer = scrollContainer.parentElement;
    }
    if (headingElement && scrollContainer) {
      const article = articleRef.current;
      if (article) article.style.paddingBottom = `${scrollContainer.clientHeight}px`;
      const containerRect = scrollContainer.getBoundingClientRect();
      const headingRect = headingElement.getBoundingClientRect();
      const targetTop = scrollContainer.scrollTop + headingRect.top - containerRect.top - scrollContainer.clientTop;
      scrollContainer.scrollTo({ top: targetTop, behavior: 'instant' as ScrollBehavior });
    }
  };

  return (
    <div ref={previewRef} className={`flex min-w-0 ${compact ? 'gap-4' : 'gap-6'}`} style={{ fontSize }}>
      <article ref={articleRef} className="min-w-0 flex-1">
        <MarkdownBody markdown={markdown} />
      </article>
      {toc.length > 0 && (
        <aside
          data-markdown-toc="true"
          className={`shrink-0 border-l border-gray-100 bg-white ${
            tocOpen
              ? compact
                ? 'w-[clamp(7.5rem,30%,11rem)] pl-2'
                : 'w-44 pl-3'
              : 'w-9'
          }`}
        >
          <div className="sticky top-4 flex flex-col" style={{ maxHeight: tocMaxHeight || undefined }}>
            <div className={`mb-2 flex items-center ${tocOpen ? 'justify-between gap-1 pr-1' : 'justify-center'}`}>
              {tocOpen && (
                <span className="flex min-w-0 items-center gap-1 text-[11px] font-semibold tracking-wide text-gray-400">
                  <ListTree className="h-3.5 w-3.5 shrink-0" />
                  <span className="truncate">{t.editor.tableOfContents}</span>
                </span>
              )}
              <button
                type="button"
                onClick={() => setTocOpen((open) => !open)}
                className="shrink-0 rounded-md p-1 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600"
                title={tocOpen ? t.editor.collapseTableOfContents : t.editor.expandTableOfContents}
                aria-label={tocOpen ? t.editor.collapseTableOfContents : t.editor.expandTableOfContents}
                aria-expanded={tocOpen}
              >
                {tocOpen ? <PanelRightClose className="h-3.5 w-3.5" /> : <ListTree className="h-3.5 w-3.5" />}
              </button>
            </div>
            {tocOpen && (
              <nav className="min-h-0 space-y-0.5 overflow-y-auto pb-2 pr-1">
                {toc.map((item) => {
                  const isActive = item.id === activeHeadingId;
                  return (
                    <a
                      key={item.id}
                      href={`#${item.id}`}
                      onClick={(event) => jumpToHeading(event, item.id)}
                      title={item.text}
                      aria-current={isActive ? 'location' : undefined}
                      className={`block truncate rounded-md py-1 pr-1 transition-colors ${
                        compact ? 'text-[12px]' : 'text-[13px]'
                      } ${
                        isActive
                          ? 'bg-primary-50 font-medium text-accent'
                          : 'text-gray-500 hover:bg-gray-50 hover:text-gray-700'
                      }`}
                      style={{ paddingLeft: `${6 + (item.level - 1) * 10}px` }}
                    >
                      {item.text}
                    </a>
                  );
                })}
              </nav>
            )}
          </div>
        </aside>
      )}
    </div>
  );
}
