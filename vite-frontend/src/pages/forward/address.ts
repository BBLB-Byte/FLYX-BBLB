export interface ForwardAddressItem {
  id: number;
  address: string;
  copying: boolean;
}

export type ForwardAddressAction =
  | { type: "none" }
  | { type: "copy"; text: string; label: string }
  | { type: "modal"; title: string; items: ForwardAddressItem[] };

const splitAddressEntries = (value: string): string[] => {
  return value
    .split(",")
    .map((item) => item.trim())
    .filter((item) => item);
};

const IPV4_HOST =
  /^(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)$/;
const IPV6_HOST =
  /^((([0-9a-fA-F]{1,4}:){7}([0-9a-fA-F]{1,4}|:))|(([0-9a-fA-F]{1,4}:){6}(:[0-9a-fA-F]{1,4}|((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})|:))|(([0-9a-fA-F]{1,4}:){5}(((:[0-9a-fA-F]{1,4}){1,2})|:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})|:))|(([0-9a-fA-F]{1,4}:){4}(((:[0-9a-fA-F]{1,4}){1,3})|((:[0-9a-fA-F]{1,4})?:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(([0-9a-fA-F]{1,4}:){3}(((:[0-9a-fA-F]{1,4}){1,4})|((:[0-9a-fA-F]{1,4}){0,2}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(([0-9a-fA-F]{1,4}:){2}(((:[0-9a-fA-F]{1,4}){1,5})|((:[0-9a-fA-F]{1,4}){0,3}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(([0-9a-fA-F]{1,4}:){1}(((:[0-9a-fA-F]{1,4}){1,6})|((:[0-9a-fA-F]{1,4}){0,4}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(:(((:[0-9a-fA-F]{1,4}){1,7})|((:[0-9a-fA-F]{1,4}){0,5}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:)))$/;
const HOSTNAME =
  /^[a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?)*$/;
const NUMERIC_DOTTED_HOST = /^[0-9]+(?:\.[0-9]+)+$/;
const PORT_TEXT = /^\d{1,5}$/;

const isValidIPv6Host = (host: string): boolean => IPV6_HOST.test(host);

export interface ForwardTargetAddress {
  host: string;
  port: number;
}

// Parses one forwarding target. IPv4, hostnames and bracketed IPv6 literals
// must carry an explicit port in 1-65535. A numeric dotted host may only be a
// valid IPv4 literal; it must never fall back to the hostname grammar.
export const parseForwardTargetAddress = (
  value: string,
): ForwardTargetAddress | null => {
  const address = value.trim();

  if (!address) return null;

  let host: string;
  let portText: string;

  if (address.startsWith("[")) {
    const close = address.indexOf("]");

    if (close < 0) return null;
    host = address.slice(1, close);
    if (address[close + 1] !== ":") return null;
    portText = address.slice(close + 2);
    if (!isValidIPv6Host(host)) return null;
  } else {
    const colon = address.lastIndexOf(":");

    if (colon <= 0) return null;
    host = address.slice(0, colon);
    portText = address.slice(colon + 1);
    // IPv6 literals must be wrapped in brackets so the port is unambiguous.
    if (host.includes(":")) return null;
    if (NUMERIC_DOTTED_HOST.test(host)) {
      if (!IPV4_HOST.test(host)) return null;
    } else if (!IPV4_HOST.test(host) && !HOSTNAME.test(host)) {
      return null;
    }
  }

  if (!PORT_TEXT.test(portText)) return null;

  const port = Number(portText);

  if (port < 1 || port > 65535) return null;

  return { host, port };
};

export const isValidForwardTargetAddress = (value: string): boolean =>
  parseForwardTargetAddress(value) !== null;

export const isValidForwardTargetAddressList = (value: string): boolean => {
  const items = value
    .split(/[,\r\n]+/)
    .map((item) => item.trim())
    .filter((item) => item);

  return items.length > 0 && items.every(isValidForwardTargetAddress);
};

// Adds a port unless the entry already is a valid host:port target. Bare
// IPv6 literals are hosts, not "host:port" strings: the trailing digits in
// "2001:db8::1" must not be mistaken for a port.
const formatAddressWithPort = (address: string, port: number): string => {
  const host = address.trim();

  if (!host) return "";
  if (parseForwardTargetAddress(host)) return host;
  if (
    host.startsWith("[") &&
    host.endsWith("]") &&
    isValidIPv6Host(host.slice(1, -1))
  ) {
    return `${host}:${port}`;
  }
  if (isValidIPv6Host(host)) return `[${host}]:${port}`;

  return `${host}:${port}`;
};

export const formatInAddress = (ipString: string, port: number): string => {
  if (!ipString) {
    return "";
  }

  const items = splitAddressEntries(ipString);

  if (items.length === 0) {
    return "";
  }

  if (!parseForwardTargetAddress(items[0]) && !port) {
    return "";
  }

  const formatted = formatAddressWithPort(items[0], port);

  if (items.length === 1) {
    return formatted;
  }

  return `${formatted} (+${items.length - 1}个)`;
};

export const formatRemoteAddress = (addressString: string): string => {
  if (!addressString) {
    return "";
  }

  const addresses = splitAddressEntries(addressString);

  if (addresses.length === 0) {
    return "";
  }

  if (addresses.length === 1) {
    return addresses[0];
  }

  return `${addresses[0]} (+${addresses.length - 1})`;
};

export const hasMultipleAddresses = (addressString: string): boolean => {
  if (!addressString) {
    return false;
  }

  return splitAddressEntries(addressString).length > 1;
};

export const resolveForwardAddressAction = (
  addressString: string,
  port: number | null,
  title: string,
): ForwardAddressAction => {
  if (!addressString) {
    return { type: "none" };
  }

  const items = splitAddressEntries(addressString);

  if (items.length === 0) {
    return { type: "none" };
  }

  if (items.length === 1) {
    return {
      type: "copy",
      text: port !== null ? formatInAddress(items[0], port) : items[0],
      label: title,
    };
  }

  const addresses =
    port !== null
      ? items.map((item) => formatAddressWithPort(item, port))
      : items;

  return {
    type: "modal",
    title: `${title} (${addresses.length}个)`,
    items: addresses.map((address, index) => ({
      id: index,
      address,
      copying: false,
    })),
  };
};
