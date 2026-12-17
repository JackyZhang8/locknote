import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react';
import { CalendarDays, ChevronLeft, ChevronRight, FileText, Image, ListTodo, ShieldCheck } from 'lucide-react';
import { BrowserOpenURL } from '../../wailsjs/runtime/runtime';
import { useI18n } from '../i18n';
import { useStore } from '../store';
import appIcon from '../assets/app-icon.png';

interface OnboardingScreenProps {
  onStart: () => void;
}

const onboardingSlides = [
  { icon: ShieldCheck, titleKey: 'secureTitle', descKey: 'secureDesc' },
  { icon: FileText, titleKey: 'notesTitle', descKey: 'notesDesc' },
  { icon: ListTodo, titleKey: 'todosTitle', descKey: 'todosDesc' },
  { icon: CalendarDays, titleKey: 'calendarTitle', descKey: 'calendarDesc' },
  { icon: Image, titleKey: 'imagesTitle', descKey: 'imagesDesc' },
] as const;

const focusStyle = 'focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary-700';
const arrowStyle = `flex h-10 w-full items-center justify-center rounded-full border border-gray-300 text-gray-700 hover:border-primary-300 hover:bg-primary-50 hover:text-primary-800 ${focusStyle}`;
const footerLinkStyle = `rounded-sm text-gray-600 hover:text-primary-800 hover:underline ${focusStyle}`;

export function OnboardingScreen({ onStart }: OnboardingScreenProps) {
  const { version } = useStore();
  const { t } = useI18n();
  const [activeIndex, setActiveIndex] = useState(0);
  const panelRef = useRef<HTMLElement>(null);
  const titleId = useId();
  const slideId = useId();
  const activeSlide = onboardingSlides[activeIndex];
  const ActiveIcon = activeSlide.icon;

  useEffect(() => {
    panelRef.current?.focus({ preventScroll: true });
  }, []);

  const goPrevious = () => {
    setActiveIndex((current) => (current === 0 ? onboardingSlides.length - 1 : current - 1));
  };

  const goNext = () => {
    setActiveIndex((current) => (current === onboardingSlides.length - 1 ? 0 : current + 1));
  };

  const handleSlideKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    if (
      event.defaultPrevented || event.nativeEvent.isComposing ||
      event.altKey || event.ctrlKey || event.metaKey || event.shiftKey
    ) {
      return;
    }

    switch (event.key) {
      case 'ArrowLeft':
        goPrevious();
        break;
      case 'ArrowRight':
        goNext();
        break;
      case 'Home':
        setActiveIndex(0);
        break;
      case 'End':
        setActiveIndex(onboardingSlides.length - 1);
        break;
      default:
        return;
    }
    event.preventDefault();
  };

  return (
    <div className="h-screen overflow-y-auto bg-background px-4 py-6 sm:px-6 sm:py-8">
      <div className="mx-auto flex min-h-full w-full max-w-4xl flex-col">
        <header className="flex flex-col items-center justify-center gap-3 text-center">
          <img
            src={appIcon}
            alt=""
            aria-hidden="true"
            className="h-20 w-20 rounded-[22px]"
          />
          <div>
            <h1 className="text-3xl font-bold text-gray-900">LockNote</h1>
            <p className="mt-1 text-sm text-gray-400">{version}</p>
          </div>
        </header>

        <main className="flex flex-auto shrink-0 items-center justify-center py-5 sm:py-7">
          <div className="w-full max-w-3xl">
            <section
              ref={panelRef}
              tabIndex={-1}
              onKeyDown={handleSlideKeyDown}
              aria-label={t.auth.welcome}
              className={`rounded-lg border border-primary-100 bg-white p-3 shadow-sm sm:p-6 ${focusStyle}`}
            >
              <div className="grid w-full grid-cols-[32px_minmax(0,1fr)_32px] items-center gap-2 sm:grid-cols-[40px_minmax(0,1fr)_40px] sm:gap-4">
                <button
                  type="button"
                  onClick={goPrevious}
                  className={arrowStyle}
                  aria-label={t.common.previous}
                  aria-controls={slideId}
                >
                  <ChevronLeft aria-hidden="true" className="h-5 w-5" />
                </button>

                <section
                  aria-labelledby={titleId}
                  className="grid min-w-0 gap-4 sm:grid-cols-[minmax(160px,220px)_minmax(0,1fr)] sm:items-center sm:gap-6"
                >
                  <div aria-hidden="true" className="flex h-24 items-center justify-center rounded-lg bg-primary-50 text-primary-700 sm:aspect-square sm:h-auto sm:min-h-[160px]">
                    <ActiveIcon className="h-12 w-12 sm:h-20 sm:w-20" />
                  </div>
                  <div className="text-left">
                    <div id={slideId} aria-live="polite" aria-atomic="true">
                      <h2 id={titleId} className="text-xl font-semibold text-gray-900 sm:text-2xl">
                        {t.onboarding[activeSlide.titleKey]}
                      </h2>
                      <p className="mt-3 max-w-md text-sm leading-6 text-gray-600">
                        {t.onboarding[activeSlide.descKey]}
                      </p>
                    </div>
                    <div className="mt-4 flex flex-wrap gap-1 sm:mt-6">
                      {onboardingSlides.map((slide, index) => (
                        <button
                          key={slide.titleKey}
                          type="button"
                          onClick={() => setActiveIndex(index)}
                          className={`group flex h-7 w-7 items-center justify-center rounded-full hover:bg-primary-50 ${focusStyle}`}
                          aria-label={t.onboarding[slide.titleKey]}
                          aria-current={index === activeIndex ? 'page' : undefined}
                          aria-controls={slideId}
                        >
                          <span
                            aria-hidden="true"
                            className={`h-2.5 rounded-full motion-safe:transition-[width,background-color] ${
                              index === activeIndex ? 'w-5 bg-primary-700' : 'w-2.5 bg-gray-500 group-hover:bg-primary-600'
                            }`}
                          />
                        </button>
                      ))}
                    </div>
                  </div>
                </section>

                <button
                  type="button"
                  onClick={goNext}
                  className={arrowStyle}
                  aria-label={t.common.next}
                  aria-controls={slideId}
                >
                  <ChevronRight aria-hidden="true" className="h-5 w-5" />
                </button>
              </div>
            </section>

            <div className="mt-5 flex justify-end sm:mt-11">
              <button
                type="button"
                onClick={onStart}
                className="flow-primary inline-flex min-w-[160px] items-center justify-center gap-2 text-sm"
              >
                <FileText aria-hidden="true" className="h-5 w-5" />
                {t.onboarding.start}
              </button>
            </div>
          </div>
        </main>

        <footer>
          <div className="flex flex-wrap items-center justify-center gap-x-4 gap-y-2 border-t border-gray-100 pt-4 text-sm">
            <button
              type="button"
              onClick={() => BrowserOpenURL('https://locknote.app')}
              className={footerLinkStyle}
            >
              {t.settings.website}
            </button>
            <button
              type="button"
              onClick={() => BrowserOpenURL('https://locknote.app/privacy')}
              className={footerLinkStyle}
            >
              {t.settings.privacy}
            </button>
            <button
              type="button"
              onClick={() => BrowserOpenURL('https://locknote.app/terms')}
              className={footerLinkStyle}
            >
              {t.settings.terms}
            </button>
            <button
              type="button"
              onClick={() => BrowserOpenURL('https://locknote.app/disclaimer')}
              className={footerLinkStyle}
            >
              {t.settings.disclaimer}
            </button>
          </div>
        </footer>
      </div>
    </div>
  );
}
