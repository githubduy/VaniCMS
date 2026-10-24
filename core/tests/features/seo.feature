@core @seo
Feature: SEO and AI-readable output

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5

  Scenario: A product page carries title, description, canonical and Product data
    When I visit "/shop/t-shirt"
    Then the page has exactly one "<h1"
    And the page contains "<title>T-shirt"
    And the page contains "<link rel=\"canonical\" href=\"http://"
    And the page contains "<meta property=\"og:title\" content=\"T-shirt"
    And the page has JSON-LD of type "Product" with price "199000" and currency "VND"

  Scenario: Search engines find every product
    Then GET "/sitemap.xml" returns 200 containing "/shop/t-shirt</loc>"
    And GET "/robots.txt" returns 200 containing "Sitemap: http://"

  Scenario: AI assistants get a site map and Markdown pages
    Then GET "/llms.txt" returns 200 containing "[T-shirt]("
    And GET "/shop/t-shirt.md" returns 200 containing "# T-shirt"
    And the response content type is "text/markdown; charset=utf-8"
    And GET "/feed.json" returns 200 containing "https://jsonfeed.org/version/1.1"
    And GET "/products.json" returns 200 containing "\"price\":199000"

  Scenario: The owner blocks AI crawlers with one switch
    When the owner turns AI crawlers off
    Then GET "/robots.txt" returns 200 containing "User-agent: GPTBot"
    And GET "/robots.txt" returns 200 containing "Disallow: /"

  Scenario: Drafts stay out of every index
    When I add the draft product "Secret hat" priced "50000"
    Then GET "/sitemap.xml" returns 200 not containing "secret-hat"
    And GET "/llms.txt" returns 200 not containing "Secret hat"
