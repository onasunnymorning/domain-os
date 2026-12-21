"use client";

import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Button } from "@/components/ui/button";
import { Search, X } from "lucide-react";
import { RegistrarStatus } from "@/lib/types/registrar";

interface TLDConfig {
  Name: string;
}

/** Values of the family filter that are not a family's name (a name is a lowercase slug). */
export const FAMILY_FILTER_ALL = "__all__";
export const FAMILY_FILTER_NONE = "__none__";

interface FamilyOption {
  name: string;
  display_name?: string;
}

interface RegistrarSearchFiltersProps {
  searchQuery: string;
  setSearchQuery: (val: string) => void;
  ianaIdQuery: string;
  setIanaIdQuery: (val: string) => void;
  statusFilter?: string;
  setStatusFilter?: (val: string) => void;
  /** "all" or a connection state: provisioned, onboarding, connected. */
  connectionFilter?: string;
  setConnectionFilter?: (val: string) => void;
  tldFilter?: string;
  setTldFilter?: (val: string) => void;
  tlds?: TLDConfig[];
  /** FAMILY_FILTER_ALL, FAMILY_FILTER_NONE or a family's name. */
  familyFilter?: string;
  setFamilyFilter?: (val: string) => void;
  families?: FamilyOption[];
  sortBy?: string;
  setSortBy?: (val: string) => void;
  className?: string;
  placeholder?: string;
}

export function RegistrarSearchFilters({
  searchQuery,
  setSearchQuery,
  ianaIdQuery,
  setIanaIdQuery,
  statusFilter,
  setStatusFilter,
  connectionFilter,
  setConnectionFilter,
  tldFilter,
  setTldFilter,
  tlds,
  familyFilter,
  setFamilyFilter,
  families,
  sortBy,
  setSortBy,
  className = "",
  placeholder = "Search registrars..."
}: RegistrarSearchFiltersProps) {
  const hasActiveFilters =
    searchQuery !== "" ||
    ianaIdQuery !== "" ||
    (statusFilter !== undefined && statusFilter !== "all") ||
    (connectionFilter !== undefined && connectionFilter !== "all") ||
    (tldFilter !== undefined && tldFilter !== "all") ||
    (familyFilter !== undefined && familyFilter !== FAMILY_FILTER_ALL);

  const handleReset = () => {
    setSearchQuery("");
    setIanaIdQuery("");
    if (setStatusFilter) setStatusFilter("all");
    if (setConnectionFilter) setConnectionFilter("all");
    if (setTldFilter) setTldFilter("all");
    if (setFamilyFilter) setFamilyFilter(FAMILY_FILTER_ALL);
    if (setSortBy) setSortBy("domains_desc");
  };

  return (
    <div className={`flex flex-wrap items-center gap-3 ${className}`}>
      <div className="flex-1 min-w-[200px]">
        <div className="relative">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
          <Input
            placeholder={placeholder}
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="pl-10 pr-9 h-9"
            title="Search registrars by name or Client ID (ClID)"
          />
          {searchQuery && (
            <button
              onClick={() => setSearchQuery("")}
              className="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
              type="button"
            >
              <X className="h-4 w-4" />
            </button>
          )}
        </div>
      </div>

      <div className="w-28 relative">
        <Input
          placeholder="IANA ID"
          inputMode="numeric"
          value={ianaIdQuery}
          onChange={(e) => setIanaIdQuery(e.target.value)}
          className="h-9 pr-8"
          title="Filter by IANA Registrar ID (numerical GURID)"
        />
        {ianaIdQuery && (
          <button
            onClick={() => setIanaIdQuery("")}
            className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
            type="button"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        )}
      </div>

      {statusFilter !== undefined && setStatusFilter && (
        <div className="w-36">
          <Select value={statusFilter} onValueChange={setStatusFilter}>
            <SelectTrigger className="h-9">
              <SelectValue placeholder="All Statuses" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All Statuses</SelectItem>
              <SelectItem value={RegistrarStatus.OK}>OK</SelectItem>
              <SelectItem value={RegistrarStatus.Readonly}>Readonly</SelectItem>
              <SelectItem value={RegistrarStatus.Terminated}>Terminated</SelectItem>
            </SelectContent>
          </Select>
        </div>
      )}

      {connectionFilter !== undefined && setConnectionFilter && (
        <div className="w-40">
          <Select value={connectionFilter} onValueChange={setConnectionFilter}>
            <SelectTrigger className="h-9" aria-label="Connection">
              <SelectValue placeholder="Any connection" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">Any connection</SelectItem>
              <SelectItem value="provisioned">Provisioned</SelectItem>
              <SelectItem value="onboarding">Onboarding</SelectItem>
              <SelectItem value="connected">Connected</SelectItem>
            </SelectContent>
          </Select>
        </div>
      )}

      {tldFilter !== undefined && setTldFilter && (
        <div className="w-36">
          <Select value={tldFilter} onValueChange={setTldFilter}>
            <SelectTrigger className="h-9">
              <SelectValue placeholder="All TLDs" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All TLDs</SelectItem>
              {tlds?.map((tld) => (
                <SelectItem key={tld.Name} value={tld.Name}>
                  .{tld.Name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}

      {familyFilter !== undefined && setFamilyFilter && (
        <div className="w-44">
          <Select value={familyFilter} onValueChange={setFamilyFilter}>
            <SelectTrigger className="h-9" aria-label="Family">
              <SelectValue placeholder="All Families" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={FAMILY_FILTER_ALL}>All Families</SelectItem>
              <SelectItem value={FAMILY_FILTER_NONE}>No family</SelectItem>
              {families?.map((f) => (
                <SelectItem key={f.name} value={f.name}>
                  {f.display_name || f.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}

      {sortBy !== undefined && setSortBy && (
        <div className="w-44">
          <Select value={sortBy} onValueChange={setSortBy}>
            <SelectTrigger className="h-9">
              <SelectValue placeholder="Sort By" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="clid_asc">Client ID (A-Z)</SelectItem>
              <SelectItem value="domains_desc">Domains (High to Low)</SelectItem>
              <SelectItem value="domains_asc">Domains (Low to High)</SelectItem>
            </SelectContent>
          </Select>
        </div>
      )}

      {hasActiveFilters && (
        <Button
          variant="ghost"
          size="sm"
          onClick={handleReset}
          className="h-9 px-3 text-muted-foreground hover:text-foreground shrink-0 gap-1.5"
          type="button"
        >
          <X className="h-4 w-4" />
          Clear filters
        </Button>
      )}
    </div>
  );
}
