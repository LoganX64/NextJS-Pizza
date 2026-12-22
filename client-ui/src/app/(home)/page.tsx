import { HomeHero } from "./components/home-hero";
import { MenuSection } from "./components/menu-section";
import { RestaurantJsonLd } from "./components/restaurant-json-ld";

export default function Home() {
  return (
    <>
      <RestaurantJsonLd />
      <HomeHero />
      <MenuSection />
    </>
  );
}
