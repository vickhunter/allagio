import { type LoaderFunctionArgs, redirect } from "react-router";

export function loader({ request }: LoaderFunctionArgs) {
  const { search, searchParams } = new URL(request.url);
  if (searchParams.has("shop")) throw redirect(`/app${search}`);
  return null;
}

export default function Landing() {
  return (
    <main>
      <h1>Allagio for Shopify</h1>
      <p>Creators recommend your products. You pay them only after a sale.</p>
      <p>Install the app from Shopify, then open it from your Shopify admin.</p>
    </main>
  );
}
