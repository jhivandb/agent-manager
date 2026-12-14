"""Unit conversion logic. Knows nothing about A2A."""

import re
from dataclasses import dataclass

# Factor to the base unit of each dimension (metre, kilogram, litre).
LINEAR_UNITS: dict[str, tuple[str, float]] = {
    "mm": ("length", 0.001),
    "cm": ("length", 0.01),
    "m": ("length", 1.0),
    "km": ("length", 1000.0),
    "in": ("length", 0.0254),
    "ft": ("length", 0.3048),
    "yd": ("length", 0.9144),
    "mi": ("length", 1609.344),
    "g": ("mass", 0.001),
    "kg": ("mass", 1.0),
    "oz": ("mass", 0.028349523125),
    "lb": ("mass", 0.45359237),
    "ml": ("volume", 0.001),
    "l": ("volume", 1.0),
    "gal": ("volume", 3.785411784),
}

TO_KELVIN = {
    "c": lambda v: v + 273.15,
    "f": lambda v: (v - 32) * 5 / 9 + 273.15,
    "k": lambda v: v,
}
FROM_KELVIN = {
    "c": lambda v: v - 273.15,
    "f": lambda v: (v - 273.15) * 9 / 5 + 32,
    "k": lambda v: v,
}

QUERY = re.compile(
    r"(?P<value>-?\d+(?:\.\d+)?)\s*(?P<source>[a-z]+)\s+(?:to|in)\s+(?P<target>[a-z]+)",
    re.IGNORECASE,
)


@dataclass(frozen=True)
class Conversion:
    value: float
    source: str
    target: str
    result: float

    def __str__(self) -> str:
        return f"{self.value:g} {self.source} = {self.result:.4g} {self.target}"


class UnsupportedConversion(ValueError):
    pass


def convert(value: float, source: str, target: str) -> Conversion:
    from_unit, to_unit = source.lower(), target.lower()
    if from_unit in TO_KELVIN and to_unit in FROM_KELVIN:
        result = FROM_KELVIN[to_unit](TO_KELVIN[from_unit](value))
    elif from_unit in LINEAR_UNITS and to_unit in LINEAR_UNITS:
        source_dimension, source_factor = LINEAR_UNITS[from_unit]
        target_dimension, target_factor = LINEAR_UNITS[to_unit]
        if source_dimension != target_dimension:
            raise UnsupportedConversion(
                f"cannot convert {source_dimension} ({source}) to {target_dimension} ({target})"
            )
        result = value * source_factor / target_factor
    else:
        raise UnsupportedConversion(f"unknown unit in '{source} to {target}'")
    return Conversion(value, source, target, result)


def find_queries(text: str) -> list[tuple[float, str, str]]:
    """Every '<number> <unit> to <unit>' phrase in the text, in order."""
    return [
        (float(m["value"]), m["source"], m["target"]) for m in QUERY.finditer(text)
    ]


SUPPORTED_UNITS = ", ".join([*LINEAR_UNITS, "C", "F", "K"])
