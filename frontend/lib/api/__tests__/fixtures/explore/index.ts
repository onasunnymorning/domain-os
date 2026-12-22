/**
 * Answers of Explore's public API, as cmd/api/explore gave them on
 * 2026-12-22 for the demonstration case of ADR 0029: the application for
 * .accounting, its peers .accountants and .accountant, and the reports of
 * July and August 2026. They were captured from the running binary on the
 * fixtures of internal/infrastructure/reference/testdata and are not edited,
 * so a test against them is a test against the Go response types.
 */
import type {
  ExploreApplicationResponse,
  ExploreComparisonComplete,
  ExploreComparisonMonthChange,
  ExploreComparisonUnavailable,
  ExploreSearchResponse,
} from '@/lib/api/explore';
import application from './application-accounting.json';
import july from './comparison-2026-07.json';
import august from './comparison-2026-08.json';
import accountantsAugust from './comparison-accountants-2026-08.json';
import monthChange from './comparison-month-change-required.json';
import unavailable from './comparison-unavailable.json';
import searchAccounting from './search-accounting.json';
import searchEmpty from './search-empty.json';
import searchRegistrars from './search-registrars.json';

export const DEMO_APPLICATION_ID = 'GEL2647T-T42189';

/** GET /applications/GEL2647T-T42189 */
export const applicationAccounting = application as unknown as ExploreApplicationResponse;
/** GET /comparison?tlds=accountant,accountants&month=2026-08 */
export const comparisonAugust = august as unknown as ExploreComparisonComplete;
/** GET /comparison?tlds=accountant,accountants&month=2026-07 */
export const comparisonJuly = july as unknown as ExploreComparisonComplete;
/** GET /comparison?tlds=accountants&month=2026-08 */
export const comparisonAccountantsAugust = accountantsAugust as unknown as ExploreComparisonComplete;
/** GET /comparison?tlds=accountant,accountants&month=2026-09 */
export const comparisonMonthChange = monthChange as unknown as ExploreComparisonMonthChange;
/** GET /comparison?tlds=accountants,nosuchtld */
export const comparisonUnavailable = unavailable as unknown as ExploreComparisonUnavailable;
/** GET /search?q=accounting */
export const searchForAccounting = searchAccounting as unknown as ExploreSearchResponse;
/** GET /search?q=zzzzqq */
export const searchWithNothing = searchEmpty as unknown as ExploreSearchResponse;
/** GET /search?q=dynadot: ten registrars, and `more` says there are others. */
export const searchForDynadot = searchRegistrars as unknown as ExploreSearchResponse;
